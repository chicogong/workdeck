package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// NotifierConfig is stored locally outside the Git-backed workspace
// (default ~/.config/workdeck/notifiers.yaml) so secrets never enter Git.
type NotifierConfig struct {
	QuietHours QuietHoursConfig  `yaml:"quiet_hours,omitempty" json:"quiet_hours,omitempty"`
	Channels   []NotifierChannel `yaml:"channels,omitempty" json:"channels,omitempty"`
}

type QuietHoursConfig struct {
	Enabled          bool   `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Start            string `yaml:"start,omitempty" json:"start,omitempty"`
	End              string `yaml:"end,omitempty" json:"end,omitempty"`
	Timezone         string `yaml:"timezone,omitempty" json:"timezone,omitempty"`
	BypassOnCritical bool   `yaml:"bypass_on_critical,omitempty" json:"bypass_on_critical,omitempty"`
}

type NotifierChannel struct {
	Name             string            `yaml:"name" json:"name"`
	Type             string            `yaml:"type" json:"type"` // bark | webhook | macos
	Enabled          bool              `yaml:"enabled" json:"enabled"`
	URL              string            `yaml:"url,omitempty" json:"url,omitempty"`
	DeviceKey        string            `yaml:"device_key,omitempty" json:"device_key,omitempty"`
	Group            string            `yaml:"group,omitempty" json:"group,omitempty"`
	Sound            string            `yaml:"sound,omitempty" json:"sound,omitempty"`
	Icon             string            `yaml:"icon,omitempty" json:"icon,omitempty"`
	Headers          map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`
	MinSeverity      string            `yaml:"min_severity,omitempty" json:"min_severity,omitempty"` // info | warn | critical
	NotifyOnRecovery bool              `yaml:"notify_on_recovery,omitempty" json:"notify_on_recovery,omitempty"`
}

type NotifyEvent struct {
	Transition string `json:"transition"` // opened | escalated | recovered | test
	NoticeID   string `json:"notice_id,omitempty"`
	Key        string `json:"key"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	Severity   string `json:"severity"`
	SourceKind string `json:"source_kind,omitempty"`
	Product    string `json:"product,omitempty"`
	URL        string `json:"url,omitempty"`
	At         string `json:"at"`
}

type NotifyDelivery struct {
	Channel string `json:"channel"`
	Type    string `json:"type"`
	Status  string `json:"status"` // sent | skipped | failed
	Reason  string `json:"reason,omitempty"`
}

var notifierHTTPClient = &http.Client{Timeout: 6 * time.Second}

var workDeckDesktopRunning = func() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	return exec.Command("pgrep", "-x", "WorkDeck").Run() == nil
}

func notifierConfigPath() string {
	if env := strings.TrimSpace(os.Getenv("WORKDECK_NOTIFIERS_CONFIG")); env != "" {
		return env
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "workdeck", "notifiers.yaml")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".config", "workdeck", "notifiers.yaml")
	}
	return filepath.Join(home, ".config", "workdeck", "notifiers.yaml")
}

func loadNotifierConfig() (NotifierConfig, string, bool, error) {
	path := notifierConfigPath()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return NotifierConfig{}, path, false, nil
	}
	if err != nil {
		return NotifierConfig{}, path, false, err
	}
	var cfg NotifierConfig
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return NotifierConfig{}, path, true, fmt.Errorf("解析通知配置 %s 失败: %w", path, err)
	}
	return cfg, path, true, nil
}

func severityRank(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return 3
	case "warn", "warning":
		return 2
	case "info":
		return 1
	default:
		return 2
	}
}

func normalizeSeverity(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "warn", nil
	}
	if v == "warning" {
		v = "warn"
	}
	switch v {
	case "info", "warn", "critical":
		return v, nil
	default:
		return "", errors.New("严重级别须为 info、warn 或 critical")
	}
}

func parseClockMinutes(hhmm string) (int, bool) {
	hStr, mStr, ok := strings.Cut(strings.TrimSpace(hhmm), ":")
	if !ok {
		return 0, false
	}
	h, err1 := strconv.Atoi(hStr)
	m, err2 := strconv.Atoi(mStr)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func inQuietHours(qh QuietHoursConfig, ref time.Time, severity string) bool {
	if !qh.Enabled {
		return false
	}
	if qh.BypassOnCritical && severityRank(severity) >= severityRank("critical") {
		return false
	}
	startMin, ok1 := parseClockMinutes(qh.Start)
	endMin, ok2 := parseClockMinutes(qh.End)
	if !ok1 || !ok2 || startMin == endMin {
		return false
	}
	loc := time.Local
	if tz := strings.TrimSpace(qh.Timezone); tz != "" && !strings.EqualFold(tz, "local") {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	localRef := ref.In(loc)
	curMin := localRef.Hour()*60 + localRef.Minute()
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	// Overnight range, e.g. 23:00 - 08:00
	return curMin >= startMin || curMin < endMin
}

func maskEndpoint(raw string) string {
	raw = strings.TrimSpace(os.ExpandEnv(raw))
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "***"
	}
	if u.Path != "" && u.Path != "/" {
		return u.Scheme + "://" + u.Host + "/***"
	}
	return u.Scheme + "://" + u.Host
}

func notifierStatus() (map[string]any, error) {
	cfg, path, exists, err := loadNotifierConfig()
	if err != nil {
		return nil, err
	}
	channels := make([]map[string]any, 0, len(cfg.Channels))
	enabledCount := 0
	for _, ch := range cfg.Channels {
		if ch.Enabled {
			enabledCount++
		}
		minSev := ch.MinSeverity
		if minSev == "" {
			minSev = "warn"
		}
		entry := map[string]any{
			"name":               ch.Name,
			"type":               strings.ToLower(strings.TrimSpace(ch.Type)),
			"enabled":            ch.Enabled,
			"min_severity":       minSev,
			"notify_on_recovery": ch.NotifyOnRecovery,
		}
		if ch.URL != "" {
			entry["endpoint"] = maskEndpoint(ch.URL)
		}
		if ch.Group != "" {
			entry["group"] = ch.Group
		}
		channels = append(channels, entry)
	}
	return map[string]any{
		"config_path":   path,
		"configured":    exists,
		"enabled_count": enabledCount,
		"quiet_hours":   cfg.QuietHours,
		"channels":      channels,
	}, nil
}

func dispatchNotifiers(ev NotifyEvent, ref time.Time, onlyChannel string) []NotifyDelivery {
	if strings.TrimSpace(os.Getenv("WORKDECK_DISABLE_NOTIFIERS")) == "1" {
		return nil
	}
	// Never read the developer's real ~/.config/workdeck/notifiers.yaml during `go test`
	// unless a test explicitly points WORKDECK_NOTIFIERS_CONFIG to a fixture.
	if testing.Testing() && strings.TrimSpace(os.Getenv("WORKDECK_NOTIFIERS_CONFIG")) == "" {
		return nil
	}
	cfg, _, exists, err := loadNotifierConfig()
	if err != nil || !exists || len(cfg.Channels) == 0 {
		return nil
	}
	if ev.At == "" {
		ev.At = ref.UTC().Format(time.RFC3339)
	}
	quiet := ev.Transition != "test" && inQuietHours(cfg.QuietHours, ref, ev.Severity)
	results := make([]NotifyDelivery, 0, len(cfg.Channels))
	for _, ch := range cfg.Channels {
		if onlyChannel != "" && !strings.EqualFold(ch.Name, onlyChannel) {
			continue
		}
		chType := strings.ToLower(strings.TrimSpace(ch.Type))
		if !ch.Enabled && onlyChannel == "" {
			continue
		}
		if ev.Transition != "test" {
			if quiet {
				results = append(results, NotifyDelivery{Channel: ch.Name, Type: chType, Status: "skipped", Reason: "quiet_hours"})
				continue
			}
			if ev.Transition == "recovered" && !ch.NotifyOnRecovery {
				results = append(results, NotifyDelivery{Channel: ch.Name, Type: chType, Status: "skipped", Reason: "recovery_disabled"})
				continue
			}
			minSev := ch.MinSeverity
			if minSev == "" {
				minSev = "warn"
			}
			if ev.Transition != "recovered" && severityRank(ev.Severity) < severityRank(minSev) {
				results = append(results, NotifyDelivery{Channel: ch.Name, Type: chType, Status: "skipped", Reason: "below_min_severity"})
				continue
			}
		}
		var sendErr error
		switch chType {
		case "bark":
			sendErr = sendBark(ch, ev)
		case "webhook":
			sendErr = sendWebhook(ch, ev)
		case "macos":
			// When WorkDeck.app is running, delegate desktop notifications to its native
			// UNUserNotificationCenter (WorkDeck app icon + click-to-reveal) instead of
			// spawning Script Editor's `osascript` banners.
			if ev.Transition != "test" && workDeckDesktopRunning() {
				results = append(results, NotifyDelivery{
					Channel: ch.Name,
					Type:    chType,
					Status:  "skipped",
					Reason:  "delegated_to_native_app",
				})
				continue
			}
			sendErr = sendMacOSNotification(ev)
		default:
			sendErr = fmt.Errorf("不支持的通知通道类型: %s", ch.Type)
		}
		if sendErr != nil {
			results = append(results, NotifyDelivery{Channel: ch.Name, Type: chType, Status: "failed", Reason: sendErr.Error()})
		} else {
			results = append(results, NotifyDelivery{Channel: ch.Name, Type: chType, Status: "sent"})
		}
	}
	return results
}

func notifierTest(in Input) (map[string]any, error) {
	cfg, path, exists, err := loadNotifierConfig()
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("未找到通知配置文件：%s（请先创建 ~/.config/workdeck/notifiers.yaml）", path)
	}
	sev, err := normalizeSeverity(in.Severity)
	if err != nil {
		return nil, err
	}
	title := singleLine(in.Title)
	if title == "" {
		title = "WorkDeck Notifier 测试通知"
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		body = "这是一条来自 WorkDeck 的测试通知，用于验证通道连通性。"
	}
	ref := time.Now()
	if in.Now != "" {
		if parsed, perr := time.Parse(time.RFC3339, in.Now); perr == nil {
			ref = parsed
		}
	}
	ev := NotifyEvent{
		Transition: "test",
		Key:        "workdeck:test",
		Title:      title,
		Body:       body,
		Severity:   sev,
		SourceKind: "manual",
		At:         ref.UTC().Format(time.RFC3339),
	}
	results := dispatchNotifiers(ev, ref, strings.TrimSpace(in.Channel))
	if in.Channel != "" && len(results) == 0 {
		return nil, fmt.Errorf("未找到名为 %q 的通知通道", in.Channel)
	}
	if len(results) == 0 && len(cfg.Channels) == 0 {
		return nil, errors.New("通知配置中未定义任何通道")
	}
	return map[string]any{
		"config_path": path,
		"results":     results,
	}, nil
}

func formatNoticeHeadline(ev NotifyEvent) string {
	prefix := ""
	switch ev.Transition {
	case "recovered":
		prefix = "[已恢复] "
	case "escalated":
		prefix = "[升级] "
	case "test":
		prefix = "[测试] "
	default:
		switch strings.ToLower(ev.Severity) {
		case "critical":
			prefix = "[严重] "
		case "warn":
			prefix = "[告警] "
		}
	}
	return prefix + ev.Title
}

func sendBark(ch NotifierChannel, ev NotifyEvent) error {
	endpoint := strings.TrimRight(strings.TrimSpace(os.ExpandEnv(ch.URL)), "/")
	if endpoint == "" {
		return errors.New("bark 通道缺少 url")
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("bark url 格式无效")
	}
	level := "active"
	switch strings.ToLower(ev.Severity) {
	case "critical":
		level = "timeSensitive"
	case "info":
		level = "passive"
	}
	if ev.Transition == "recovered" {
		level = "passive"
	}
	group := ch.Group
	if group == "" {
		group = "WorkDeck"
	}
	payload := map[string]any{
		"title": formatNoticeHeadline(ev),
		"body":  ev.Body,
		"group": group,
		"level": level,
	}
	if ch.Sound != "" {
		payload["sound"] = ch.Sound
	}
	if ch.Icon != "" {
		payload["icon"] = ch.Icon
	}
	if ev.URL != "" {
		payload["url"] = ev.URL
	}
	targetURL := endpoint
	if key := strings.TrimSpace(os.ExpandEnv(ch.DeviceKey)); key != "" {
		payload["device_key"] = key
		if !strings.HasSuffix(targetURL, "/push") {
			targetURL += "/push"
		}
	}
	return postJSON(targetURL, payload, ch.Headers)
}

func sendWebhook(ch NotifierChannel, ev NotifyEvent) error {
	endpoint := strings.TrimSpace(os.ExpandEnv(ch.URL))
	if endpoint == "" {
		return errors.New("webhook 通道缺少 url")
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("webhook url 格式无效")
	}
	payload := map[string]any{
		"event":       "workdeck.notice." + ev.Transition,
		"transition":  ev.Transition,
		"notice_id":   ev.NoticeID,
		"key":         ev.Key,
		"title":       ev.Title,
		"headline":    formatNoticeHeadline(ev),
		"body":        ev.Body,
		"severity":    ev.Severity,
		"source_kind": ev.SourceKind,
		"product":     ev.Product,
		"url":         ev.URL,
		"timestamp":   ev.At,
	}
	return postJSON(endpoint, payload, ch.Headers)
}

func postJSON(targetURL string, payload map[string]any, headers map[string]string) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "WorkDeck-Notifier/1.0")
	for k, v := range headers {
		req.Header.Set(k, os.ExpandEnv(v))
	}
	resp, err := notifierHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func sendMacOSNotification(ev NotifyEvent) error {
	if runtime.GOOS != "darwin" {
		return errors.New("macos 通知仅支持 macOS 系统")
	}
	script := `on run argv
display notification (item 2 of argv) with title (item 1 of argv) subtitle "WorkDeck"
end run`
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "osascript", "-e", script, formatNoticeHeadline(ev), ev.Body)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("osascript 失败: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
