package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) export(path string) (any, error) {
	if path == "" {
		return nil, errors.New("请指定导出路径")
	}
	if e := validateLocation(path); e != nil {
		return nil, e
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".workdeck-export-")
	if e != nil {
		return nil, e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := zip.NewWriter(tmp)
	write := func(n string, b []byte) error {
		w, e := z.Create(n)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	if e = write(fm, []byte(manifest)); e != nil {
		return nil, e
	}
	for _, r := range s.list() {
		b, e := encode(r)
		if e != nil {
			return nil, e
		}
		if e = write(filename(r), b); e != nil {
			return nil, e
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	if e = tmp.Close(); e != nil {
		return nil, e
	}
	if e = os.Link(tmp.Name(), path); e != nil {
		return nil, fmt.Errorf("导出目标须为新文件: %w", e)
	}
	return map[string]any{"path": path, "records": len(s.Records)}, nil
}
func (s *Store) restore(path string) (any, error) {
	if len(s.Records) > 0 {
		return nil, errors.New("只支持恢复到空白工作区")
	}
	if e := validateLocation(path); e != nil {
		return nil, e
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		return nil, e
	}
	defer z.Close()
	const limit = 64 << 20
	size := 0
	seen := map[string]bool{}
	var records []Record
	valid := false
	for _, f := range z.File {
		if seen[f.Name] || len(seen) >= 20000 || f.UncompressedSize64 > limit || !f.Mode().IsRegular() {
			return nil, errors.New("压缩包条目无效")
		}
		seen[f.Name] = true
		rd, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(rd, int64(limit-size+1)))
		rd.Close()
		if e != nil {
			return nil, e
		}
		size += len(b)
		if size > limit {
			return nil, errors.New("压缩包超过 64 MiB")
		}
		if f.Name == fm {
			valid = string(b) == manifest
			continue
		}
		r, e := decode(b)
		if e != nil {
			return nil, e
		}
		if f.Name != filename(r) {
			return nil, errors.New("压缩包路径与记录不符")
		}
		if r.State == "doing" {
			r.State = "blocked"
			r.Owner = ""
			r.log("workdeck", "restore", "换机恢复，确认原执行者已停止后重新开放领取")
		}
		records = append(records, r)
	}
	if !valid {
		return nil, errors.New("不是可识别的 WorkDeck 数据包")
	}
	return map[string]any{"restored": len(records)}, s.save(records...)
}
func gitSync(dir, mode string) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		b, e := cmd.CombinedOutput()
		if e != nil {
			return "", fmt.Errorf("git %s 失败: %s", args[0], strings.TrimSpace(string(b)))
		}
		return strings.TrimSpace(string(b)), nil
	}
	top, e := git("rev-parse", "--show-toplevel")
	if e != nil {
		return nil, e
	}
	top, _ = filepath.EvalSymlinks(top)
	real, e := filepath.EvalSymlinks(dir)
	if e != nil || real != top {
		return nil, errors.New("数据目录必须是独立 Git 仓库的根")
	}
	switch mode {
	case "", "status":
		return git("status", "--short", "--branch")
	case "pull", "push":
		status, e := git("status", "--porcelain")
		if e != nil {
			return nil, e
		}
		if status != "" {
			return nil, errors.New("请先检查并提交工作区记录，再同步")
		}
		if mode == "pull" {
			return git("pull", "--ff-only")
		}
		return git("push")
	default:
		return nil, errors.New("sync 支持 status、pull 或 push")
	}
}
