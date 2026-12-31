package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Location struct {
	Root string `json:"root"`
	Data string `json:"data"`
}

func preferencesDir() string {
	base, _ := os.UserConfigDir()
	return filepath.Join(base, "WorkDeck")
}

func selectedRoot() (string, error) {
	b, err := os.ReadFile(filepath.Join(preferencesDir(), "root.json"))
	if os.IsNotExist(err) {
		home, err := os.UserHomeDir()
		return filepath.Join(home, "Github"), err
	}
	if err != nil {
		return "", err
	}
	var root string
	if err = json.Unmarshal(b, &root); err != nil || !filepath.IsAbs(root) {
		return "", errors.New("工作区位置设置无效，请重新选择目录")
	}
	return root, nil
}

func resolveLocation(root, data string) (Location, error) {
	var err error
	if root == "" {
		root, err = selectedRoot()
		if err != nil {
			return Location{}, err
		}
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return Location{}, err
	}
	if err = validateLocation(root); err != nil {
		return Location{}, err
	}
	if data == "" {
		// Previously selected standalone stores are also valid workspace roots.
		if filepath.Base(root) == ".workdeck" {
			root = filepath.Dir(root)
		}
		if err := regular(root, fm); err != nil {
			return Location{}, err
		}
		marker, err := os.ReadFile(filepath.Join(root, fm))
		if err != nil && !os.IsNotExist(err) {
			return Location{}, err
		}
		if string(marker) == manifest {
			data = root
		} else {
			data = filepath.Join(root, ".workdeck")
		}
	}
	data, err = filepath.Abs(data)
	if err != nil {
		return Location{}, err
	}
	return Location{root, data}, validateDataDir(data)
}

// An upgrade takes a consistent copy before publishing the new location. Keep
// the original intact and never combine two independently edited stores.
func (l Location) prepare() error {
	if err := guardCloudCheckout(l.Data); err != nil {
		return err
	}
	legacy := filepath.Join(preferencesDir(), "Workspace")
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if l.Root == filepath.Join(home, "Github") && l.Data == filepath.Join(l.Root, ".workdeck") {
		if _, err := os.Lstat(l.Data); err == nil {
			return initDir(l.Data)
		} else if !os.IsNotExist(err) {
			return err
		}
		_, oldErr := os.Stat(filepath.Join(legacy, fm))
		if oldErr == nil {
			_, err = withStore(legacy, func(s *Store) (any, error) {
				if _, err := os.Lstat(l.Data); err == nil {
					return nil, nil
				} else if !os.IsNotExist(err) {
					return nil, err
				}
				for _, r := range s.Records {
					if r.State == "doing" {
						return nil, errors.New("旧工作区仍有已领取任务，请交付或释放后再迁移")
					}
				}
				if _, err := os.Lstat(filepath.Join(legacy, ".git")); err == nil {
					return nil, errors.New("旧工作区由 Git 管理，请通过「打开工作区」选择原目录或迁移后的独立仓库")
				} else if !os.IsNotExist(err) {
					return nil, err
				}
				if err := os.MkdirAll(l.Root, 0700); err != nil {
					return nil, err
				}
				stage, err := os.MkdirTemp(l.Root, ".workdeck-upgrade-")
				if err != nil {
					return nil, err
				}
				defer os.RemoveAll(stage)
				if err = os.CopyFS(stage, os.DirFS(legacy)); err != nil {
					return nil, fmt.Errorf("旧工作区复制失败：%w", err)
				}
				if err := filepath.WalkDir(stage, func(path string, entry os.DirEntry, err error) error {
					if err == nil && entry.Type()&os.ModeSymlink != 0 {
						return errors.New("旧工作区包含符号链接，请先核对其目标再迁移")
					}
					return err
				}); err != nil {
					return nil, err
				}
				return nil, os.Rename(stage, l.Data)
			})
			if err != nil {
				return err
			}
		} else if oldErr != nil && !os.IsNotExist(oldErr) {
			return oldErr
		}
	}
	return initDir(l.Data)
}

// An explicit non-default sandbox path is still usable for local demos/tests.
// A cloud agent must never manufacture a missing shared checkout.
func guardCloudCheckout(dir string) error {
	cloud := os.Getenv("WORKDECK_CLOUD") == "1" || os.Getenv("CODEX_ENVIRONMENT_ID") != "" || os.Getenv("CODESPACES") == "true" || os.Getenv("GITPOD_WORKSPACE_ID") != ""
	if !cloud || filepath.Base(filepath.Clean(dir)) != ".workdeck" {
		return nil
	}
	if raw, err := os.ReadFile(filepath.Join(dir, fm)); err != nil || string(raw) != manifest {
		return errors.New("云端缺少有效的 .workdeck，已停止初始化。先运行 workdeck workspace.paths，恢复既有数据仓并核对分支和上游")
	}
	return nil
}
