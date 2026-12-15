package gitdesk

import (
	"encoding/json"
	"errors"
	"handoff.local/demo/internal/localfolder"
	"os"
	"path/filepath"
	"runtime"
)

// Scope persisted selections to the OS profile, installation and coordinator.
// Keep them outside repositories and shared project data.
func New(scope string) *Desk {
	d := &Desk{}
	if runtime.GOOS == "windows" {
		base, err := os.UserCacheDir()
		wd, e := os.Getwd()
		if err == nil && e == nil {
			d.TrustDir = filepath.Join(base, "Workspace", "Git", digest(wd+"\x00"+scope))
		}
	}
	return d
}

type selection struct {
	Root     string
	FolderID string
	GitID    string
}

func identify(root string) (selection, error) {
	if !localfolder.Valid(root) {
		return selection{}, errors.New("请在本机选择普通项目文件夹，不能使用盘符根目录或链接")
	}
	id, e := localfolder.Identity(root)
	if e != nil {
		return selection{}, errors.New("无法核对本机目录")
	}
	s := selection{Root: root, FolderID: id}
	meta := filepath.Join(root, ".git")
	if _, err := os.Lstat(meta); os.IsNotExist(err) {
		return s, nil
	}
	if !localfolder.Valid(meta) {
		return selection{}, errors.New("请选择包含普通 .git 文件夹的仓库根目录")
	}
	s.GitID, e = localfolder.Identity(meta)
	if e != nil {
		return selection{}, errors.New("无法核对 Git 仓库")
	}
	return s, nil
}

func readSelection(name string) (selection, error) {
	var s selection
	b, err := os.ReadFile(name)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil || json.Unmarshal(b, &s) != nil || s.FolderID == "" || s.Root == "" {
		return selection{}, errors.New("无法读取受信任目录，请移除记录并重新选择")
	}
	return s, nil
}

func saveSelection(name string, s selection) error {
	dir := filepath.Dir(name)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(dir, "selection-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	e = json.NewEncoder(tmp).Encode(s)
	closeErr := tmp.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), name)
}

func forget(names ...string) error {
	for _, name := range names {
		if name == "" {
			continue
		}
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
