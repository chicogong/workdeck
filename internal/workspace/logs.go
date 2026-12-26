package workspace

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	defaultLogMaxBytes    int64 = 5 * 1024 * 1024 // 5 MiB
	defaultLogKeepBackups       = 3
	defaultBudgetKeepDays       = 14
	defaultLogTailLines         = 50
	maxLogTailLines             = 1000
)

var (
	budgetCountPattern = regexp.MustCompile(`^worker-budget-.+-(\d{4}-\d{2}-\d{2})\.count$`)
	plistLogPathRe     = regexp.MustCompile(`<key>StandardOutPath</key>\s*<string>([^<]+)</string>`)
)

// LogFileSummary reports persistent/legacy daemon log metadata and optional tail lines.
type LogFileSummary struct {
	Source     string   `json:"source"`
	Path       string   `json:"path"`
	Legacy     bool     `json:"legacy,omitempty"`
	Exists     bool     `json:"exists"`
	SizeBytes  int64    `json:"size_bytes"`
	ModifiedAt string   `json:"modified_at,omitempty"`
	Lines      []string `json:"lines,omitempty"`
}

// LogsReport is returned by `workdeck logs`.
type LogsReport struct {
	LogsDir       string           `json:"logs_dir"`
	Source        string           `json:"source"`
	Tail          int              `json:"tail"`
	Files         []LogFileSummary `json:"files"`
	PrunedBudgets int              `json:"pruned_budgets,omitempty"`
}

// DefaultLogsDir returns the persistent per-user log directory for WorkDeck daemons.
func DefaultLogsDir() string {
	if env := strings.TrimSpace(os.Getenv("WORKDECK_LOGS_DIR")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if runtime.GOOS == "darwin" {
			return filepath.Join(home, "Library", "Logs", "WorkDeck")
		}
		if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
			return filepath.Join(xdg, "workdeck", "logs")
		}
		return filepath.Join(home, ".local", "state", "workdeck", "logs")
	}
	return filepath.Join(os.TempDir(), "workdeck-logs")
}

func daemonLogFileName(source string) (string, error) {
	switch source {
	case "tick":
		return LaunchdLabel + ".log", nil
	case "workers":
		return WorkerLaunchdLabel + ".log", nil
	default:
		return "", fmt.Errorf("无效的日志来源 %q，可选值：all / tick / workers", source)
	}
}

func legacyDaemonLogPath(source string) string {
	switch source {
	case "tick":
		return filepath.Join(os.TempDir(), LaunchdLabel+".log")
	case "workers":
		return filepath.Join(os.TempDir(), "workdeck-workers", WorkerLaunchdLabel+".log")
	default:
		return ""
	}
}

// DaemonLogPath returns the preferred persistent log path for a daemon source.
func DaemonLogPath(source string) (string, error) {
	name, err := daemonLogFileName(source)
	if err != nil {
		return "", err
	}
	return filepath.Join(DefaultLogsDir(), name), nil
}

func plistConfiguredLogPath(plistPath string) string {
	b, err := os.ReadFile(plistPath)
	if err != nil {
		return ""
	}
	m := plistLogPathRe.FindSubmatch(b)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(string(m[1]))
}

func isEphemeralTempPath(p string) bool {
	if p == "" {
		return false
	}
	clean := filepath.Clean(p)
	tmp := filepath.Clean(os.TempDir())
	if tmp != "" && (clean == tmp || strings.HasPrefix(clean, tmp+string(os.PathSeparator))) {
		return true
	}
	return strings.HasPrefix(clean, "/var/folders/") || strings.HasPrefix(clean, "/tmp/")
}

// RotateLogIfNeeded rotates path into path.1..path.keepBackups when size exceeds maxBytes.
func RotateLogIfNeeded(path string, maxBytes int64, keepBackups int) (bool, error) {
	if maxBytes <= 0 {
		maxBytes = defaultLogMaxBytes
	}
	if keepBackups <= 0 {
		keepBackups = defaultLogKeepBackups
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if info.Size() < maxBytes {
		return false, nil
	}
	// Remove oldest backup and shift existing backups up.
	oldest := fmt.Sprintf("%s.%d", path, keepBackups)
	_ = os.Remove(oldest)
	for i := keepBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", path, i)
		dst := fmt.Sprintf("%s.%d", path, i+1)
		if _, statErr := os.Stat(src); statErr == nil {
			_ = os.Rename(src, dst)
		}
	}
	if err := os.Rename(path, path+".1"); err != nil {
		return false, err
	}
	// Re-create empty file with restrictive permissions so readers/launchd find a clean target.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err == nil {
		_ = f.Close()
	}
	return true, nil
}

// PruneOldWorkerBudgetFiles removes worker-budget-<agent>-YYYY-MM-DD.count files older than keepDays.
func PruneOldWorkerBudgetFiles(stateDir string, refTime time.Time, keepDays int) (int, error) {
	if keepDays <= 0 {
		keepDays = defaultBudgetKeepDays
	}
	entries, err := os.ReadDir(stateDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cutoff := refTime.Truncate(24*time.Hour).AddDate(0, 0, -keepDays)
	removed := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := budgetCountPattern.FindStringSubmatch(e.Name())
		if len(m) < 2 {
			continue
		}
		dt, perr := time.Parse("2006-01-02", m[1])
		if perr != nil {
			continue
		}
		if dt.Before(cutoff) {
			if rmErr := os.Remove(filepath.Join(stateDir, e.Name())); rmErr == nil {
				removed++
			}
		}
	}
	return removed, nil
}

func readTailLines(path string, n int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if n <= 0 {
		return nil, nil
	}
	ring := make([]string, 0, n)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if len(ring) < n {
			ring = append(ring, line)
		} else {
			copy(ring, ring[1:])
			ring[n-1] = line
		}
	}
	return ring, sc.Err()
}

func inspectDaemonLog(source string, tail int, includeLines bool) LogFileSummary {
	preferred, err := DaemonLogPath(source)
	if err != nil {
		return LogFileSummary{Source: source}
	}
	target := preferred
	legacy := false
	info, statErr := os.Stat(preferred)
	if statErr != nil {
		// Check the installed plist first; if it already targets a persistent path
		// (e.g. RunAtLoad=false before first sweep), do not fall back to stale temp logs.
		var plistPath string
		if source == "tick" {
			plistPath, _ = defaultLaunchdPlistPath()
		} else {
			plistPath, _ = workerDaemonPlistPath("")
		}
		configured := plistConfiguredLogPath(plistPath)
		if configured != "" && !isEphemeralTempPath(configured) {
			target = configured
		} else {
			candidates := []string{}
			if configured != "" {
				candidates = append(candidates, configured)
			}
			if leg := legacyDaemonLogPath(source); leg != "" {
				candidates = append(candidates, leg)
			}
			for _, c := range candidates {
				if c == preferred {
					continue
				}
				if ci, cerr := os.Stat(c); cerr == nil {
					target = c
					info = ci
					statErr = nil
					legacy = isEphemeralTempPath(c)
					break
				}
			}
		}
	}
	sum := LogFileSummary{
		Source: source,
		Path:   target,
		Legacy: legacy,
		Exists: statErr == nil,
	}
	if statErr == nil && info != nil {
		sum.SizeBytes = info.Size()
		sum.ModifiedAt = info.ModTime().UTC().Format(time.RFC3339)
		if includeLines && tail > 0 {
			if lines, rerr := readTailLines(target, tail); rerr == nil {
				sum.Lines = lines
			}
		}
	}
	return sum
}

// ReadDaemonLogs returns daemon log summaries and tail lines without mutating workspace records.
func ReadDaemonLogs(source string, tail int) (LogsReport, error) {
	src := strings.ToLower(strings.TrimSpace(source))
	if src == "" {
		src = "all"
	}
	var sources []string
	switch src {
	case "all":
		sources = []string{"tick", "workers"}
	case "tick", "workers":
		sources = []string{src}
	default:
		return LogsReport{}, fmt.Errorf("无效的日志来源 %q，可选值：all / tick / workers", source)
	}
	if tail <= 0 {
		tail = defaultLogTailLines
	}
	if tail > maxLogTailLines {
		tail = maxLogTailLines
	}
	files := make([]LogFileSummary, 0, len(sources))
	for _, s := range sources {
		files = append(files, inspectDaemonLog(s, tail, true))
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Source < files[j].Source })
	return LogsReport{
		LogsDir: DefaultLogsDir(),
		Source:  src,
		Tail:    tail,
		Files:   files,
	}, nil
}

func maintainDaemonLog(source string) {
	p, err := DaemonLogPath(source)
	if err != nil {
		return
	}
	_, _ = RotateLogIfNeeded(p, defaultLogMaxBytes, defaultLogKeepBackups)
}
