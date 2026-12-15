package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"strings"

	"handoff.local/demo/internal/ghsync"
)

// Never run Git in the workbench service or on a path from the task packet.
// The operator invokes this client from their own trusted checkout.
type gitDir string

func (dir gitDir) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = string(dir)
	cmd.Stderr = os.Stderr
	// In particular a parent Git hook must not redirect a new checkout.
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("Git 操作失败 (%s)，请检查 Git 安装、仓库权限和网络连接：%w", args[0], err)
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func (dir gitDir) snapshot(repo string, input io.Reader, output io.Writer) (string, error) {
	if prefix, err := dir.git("rev-parse", "--show-prefix"); err != nil || prefix != "" {
		return "", errors.New("请在原机 Git 项目根目录执行推送命令")
	}
	origin, err := dir.git("remote", "get-url", "--push", "--all", "origin")
	if err != nil || !strings.EqualFold(ghsync.Repository(origin), repo) || repo == "" {
		return "", errors.New("当前仓库的 origin 推送地址与项目不符，请核对 GitHub HTTPS 地址")
	}
	head, err := dir.git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || !ghsync.ValidCommit(head) {
		return "", errors.New("请先创建首次提交，并确认仓库使用 SHA-1")
	}
	tree, err := dir.git("write-tree")
	if err != nil {
		return "", err
	}
	changed, err := dir.git("diff", "--no-renames", "--name-only", "-z", head, tree)
	if err != nil {
		return "", err
	}
	files, err := dir.git("ls-tree", "-rz", "--name-only", tree)
	if err != nil {
		return "", err
	}
	for _, path := range strings.Split(files, "\x00") {
		if ghsync.SensitivePath(path) {
			return "", fmt.Errorf("快照含可能敏感的文件 %q，请先检查并移出版本控制", path)
		}
	}
	pending, err := dir.git("status", "--porcelain", "-z", "--untracked-files=normal")
	if err != nil {
		return "", err
	}
	fmt.Fprintf(output, "目标 %s\n将推送提交 %s 及其历史和以下暂存改动到独立交接分支。\n", repo, head)
	if changed == "" {
		fmt.Fprintln(output, "没有暂存改动，将使用当前提交。")
	}
	for _, name := range strings.Split(changed, "\x00") {
		if name != "" {
			fmt.Fprintf(output, "  %q\n", name)
		}
	}
	if pending != "" {
		fmt.Fprintln(output, "未暂存、未跟踪及忽略的修改不会上传。请先用 git status 和 git diff --cached 核对。")
	}
	slug := strings.TrimSuffix(strings.TrimPrefix(repo, "https://github.com/"), ".git")
	fmt.Fprintf(output, "确认仓库可见性、历史和文件不含凭证后，输入 %s 继续，直接回车取消：", slug)
	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != slug {
		return "", errors.New("已取消推送")
	}
	if changed == "" {
		return head, nil
	}
	// Commit the reviewed tree, leaving HEAD, the user's branch and index alone.
	return dir.git("commit-tree", tree, "-p", head, "-m", "Handoff workspace snapshot")
}

func (dir gitDir) publish(repo string, input io.Reader, output io.Writer) error {
	repo = ghsync.Repository(repo)
	sha, err := dir.snapshot(repo, input, output)
	if err != nil {
		return err
	}
	return dir.push(repo, sha, output)
}

func (dir gitDir) push(repo, sha string, output io.Writer) error {
	if !ghsync.ValidCommit(sha) {
		return errors.New("无效的快照版本")
	}
	if _, err := dir.git("push", "--no-follow-tags", "--recurse-submodules=no", repo, sha+":refs/heads/handoff/"+sha); err != nil {
		return err
	}
	fmt.Fprintf(output, "\n已推送到 GitHub。将下方完整提交号粘贴到「换设备接续」\n%s\n", sha)
	return nil
}

func restoreGitHub(parent, repo, sha string) (string, error) {
	repo = ghsync.Repository(repo)
	if repo == "" || !ghsync.ValidCommit(sha) {
		return "", errors.New("请提供 GitHub HTTPS 地址和 40 位交接提交号")
	}
	path, err := os.MkdirTemp(parent, "work-"+sha[:8]+"-")
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir := gitDir(path)
	if _, err = dir.git("init", "-q"); err != nil {
		return "", err
	}
	if _, err = dir.git("remote", "add", "origin", repo); err != nil {
		return "", err
	}
	// Fetch only the requested branch and check its tip before writing files.
	if _, err = dir.git("fetch", "--no-tags", "--no-recurse-submodules", "origin", "refs/heads/handoff/"+sha); err != nil {
		return "", err
	}
	actual, err := dir.git("rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil || actual != sha {
		return "", errors.New("远端分支和交接提交号不符，已停止检出")
	}
	if _, err = dir.git("switch", "-q", "-c", "work/"+sha[:12], sha); err != nil {
		return "", err
	}
	return path, nil
}
