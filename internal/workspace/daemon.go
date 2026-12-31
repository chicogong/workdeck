package workspace

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const LaunchdLabel = "com.aimake.workdeck.tick"

// DaemonStatus describes the local macOS launchd single-tick agent state.
type DaemonStatus struct {
	Platform   string `json:"platform"`
	Label      string `json:"label"`
	PlistPath  string `json:"plist_path"`
	Installed  bool   `json:"installed"`
	Loaded     bool   `json:"loaded"`
	Interval   int    `json:"interval,omitempty"`
	BinaryPath string `json:"binary_path,omitempty"`
	DataDir    string `json:"data_dir,omitempty"`
	HostTag    string `json:"host_tag,omitempty"`
	LogPath    string `json:"log_path,omitempty"`
	WithSync   bool   `json:"with_sync,omitempty"`
	PlistXML   string `json:"plist_xml,omitempty"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

func defaultLaunchdPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", LaunchdLabel+".plist"), nil
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// RenderLaunchdPlist builds a standard macOS LaunchAgent plist running a single
// periodic `workdeck schedule tick` command (RunAtLoad + StartInterval).
func RenderLaunchdPlist(binaryPath, dataDir, hostTag, logPath string, intervalSeconds int) string {
	return RenderLaunchdPlistWithSync(binaryPath, dataDir, hostTag, logPath, intervalSeconds, false)
}

// RenderLaunchdPlistWithSync builds the macOS LaunchAgent plist and optionally
// appends `--with-sync` so the single heartbeat daemon also runs conflict-safe
// a verified fast-forward for the scheduled records only.
func RenderLaunchdPlistWithSync(binaryPath, dataDir, hostTag, logPath string, intervalSeconds int, withSync bool) string {
	if intervalSeconds < 60 {
		intervalSeconds = 900
	}
	args := []string{
		binaryPath,
		"--dir",
		dataDir,
		"schedule",
		"tick",
		"--actor",
		"launchd",
	}
	if strings.TrimSpace(hostTag) != "" {
		args = append(args, "--host", strings.TrimSpace(hostTag))
	}
	if withSync {
		args = append(args, "--with-sync")
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n")
	b.WriteString("<dict>\n")
	fmt.Fprintf(&b, "  <key>Label</key>\n  <string>%s</string>\n", xmlEscape(LaunchdLabel))
	b.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
	for _, a := range args {
		fmt.Fprintf(&b, "    <string>%s</string>\n", xmlEscape(a))
	}
	b.WriteString("  </array>\n")
	b.WriteString("  <key>RunAtLoad</key>\n  <true/>\n")
	fmt.Fprintf(&b, "  <key>StartInterval</key>\n  <integer>%d</integer>\n", intervalSeconds)
	if logPath != "" {
		fmt.Fprintf(&b, "  <key>StandardOutPath</key>\n  <string>%s</string>\n", xmlEscape(logPath))
		fmt.Fprintf(&b, "  <key>StandardErrorPath</key>\n  <string>%s</string>\n", xmlEscape(logPath))
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func resolveWorkdeckBinary() string {
	if p, err := exec.LookPath("workdeck"); err == nil && p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		return exe
	}
	return "/opt/homebrew/bin/workdeck"
}

func launchctlLoaded() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	uid := strconv.Itoa(os.Getuid())
	cmd := exec.Command("launchctl", "print", fmt.Sprintf("gui/%s/%s", uid, LaunchdLabel))
	return cmd.Run() == nil
}

func scheduleInstallDaemon(dir string, in Input) (DaemonStatus, error) {
	if hasGitStore(dir) && !in.DryRun && (!in.WithSync || !explicitHost(in.HostTag)) {
		return DaemonStatus{}, fmt.Errorf("共享调度须设置 --host TAG --with-sync")
	}
	interval := in.Interval
	if interval == 0 {
		interval = 900
	}
	if interval < 60 {
		return DaemonStatus{}, errors.New("守护轮询间隔 --interval 不能小于 60 秒")
	}
	plistPath := strings.TrimSpace(in.Path)
	customPath := plistPath != ""
	if plistPath == "" {
		var err error
		plistPath, err = defaultLaunchdPlistPath()
		if err != nil {
			return DaemonStatus{}, err
		}
	}
	binPath := resolveWorkdeckBinary()
	logDir := DefaultLogsDir()
	_ = os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, LaunchdLabel+".log")
	content := RenderLaunchdPlistWithSync(binPath, dir, in.HostTag, logPath, interval, in.WithSync)

	st := DaemonStatus{
		Platform:   runtime.GOOS,
		Label:      LaunchdLabel,
		PlistPath:  plistPath,
		Installed:  false,
		Loaded:     false,
		Interval:   interval,
		BinaryPath: binPath,
		DataDir:    dir,
		HostTag:    strings.TrimSpace(in.HostTag),
		LogPath:    logPath,
		WithSync:   in.WithSync,
		DryRun:     in.DryRun,
	}
	if in.DryRun {
		st.PlistXML = content
		return st, nil
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0755); err != nil {
		return st, err
	}
	if err := atomicWrite(filepath.Dir(plistPath), filepath.Base(plistPath), []byte(content)); err != nil {
		return st, err
	}
	st.Installed = true

	if runtime.GOOS == "darwin" && !customPath {
		uid := strconv.Itoa(os.Getuid())
		domain := "gui/" + uid
		_ = exec.Command("launchctl", "bootout", domain, plistPath).Run()
		if out, err := exec.Command("launchctl", "bootstrap", domain, plistPath).CombinedOutput(); err != nil {
			return st, fmt.Errorf("已写入 plist，但 launchctl bootstrap 失败: %s (%w)", strings.TrimSpace(string(out)), err)
		}
		st.Loaded = launchctlLoaded()
	}
	return st, nil
}

func scheduleUninstallDaemon(in Input) (DaemonStatus, error) {
	plistPath := strings.TrimSpace(in.Path)
	customPath := plistPath != ""
	if plistPath == "" {
		var err error
		plistPath, err = defaultLaunchdPlistPath()
		if err != nil {
			return DaemonStatus{}, err
		}
	}
	if runtime.GOOS == "darwin" && !customPath {
		uid := strconv.Itoa(os.Getuid())
		_ = exec.Command("launchctl", "bootout", "gui/"+uid, plistPath).Run()
	}
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return DaemonStatus{}, err
	}
	return DaemonStatus{
		Platform:  runtime.GOOS,
		Label:     LaunchdLabel,
		PlistPath: plistPath,
		Installed: false,
		Loaded:    false,
	}, nil
}

func scheduleDaemonStatus(in Input) (DaemonStatus, error) {
	plistPath := strings.TrimSpace(in.Path)
	if plistPath == "" {
		var err error
		plistPath, err = defaultLaunchdPlistPath()
		if err != nil {
			return DaemonStatus{}, err
		}
	}
	_, statErr := os.Stat(plistPath)
	installed := statErr == nil
	logPath := ""
	if installed {
		logPath = plistConfiguredLogPath(plistPath)
	}
	return DaemonStatus{
		Platform:  runtime.GOOS,
		Label:     LaunchdLabel,
		PlistPath: plistPath,
		Installed: installed,
		Loaded:    installed && launchctlLoaded(),
		LogPath:   logPath,
	}, nil
}
