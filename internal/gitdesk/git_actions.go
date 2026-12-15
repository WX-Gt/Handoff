package gitdesk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"handoff.local/demo/internal/ghsync"
)

var githubName = regexp.MustCompile("^[A-Za-z0-9_.-]{1,100}$")

func (c checkout) run(q Request, gh func(context.Context, string, string) (string, error)) (State, error) {
	s, e := c.status()
	if e != nil || q.Action == "status" {
		return s, e
	}
	if q.Stamp != s.Stamp {
		return s, errors.New("仓库状态已变化，请刷新后核对")
	}
	if !s.Ready && q.Action != "account" && q.Action != "init" && q.Action != "clone" {
		return s, errors.New("请先初始化或克隆仓库")
	}
	repo := ghsync.Repository(q.Repo)
	if gh == nil {
		gh = githubPrivate
	}
	notice := ""
	switch q.Action {
	case "init":
		if s.Ready {
			return s, errors.New("已经初始化")
		}
		_, e = c.git("init", "-b", "main")
		notice = "已初始化 main 分支，尚未提交或上传文件。"
	case "clone":
		entries, err := os.ReadDir(c.root)
		if s.Ready || repo == "" || err != nil || len(entries) != 0 {
			return s, errors.New("请选择空目录并填写 GitHub HTTPS 地址")
		}
		_, e = c.git("clone", "--no-recurse-submodules", "--", repo, ".")
		notice = "已克隆仓库。"
	case "account":
		s.Login, e = gh(c.ctx, "", "")
		return s, e
	case "bind", "create":
		if s.Other || s.Repo != "" {
			return s, errors.New("已有 origin，工作台不会改写原地址")
		}
		if q.Action == "create" {
			if !githubName.MatchString(q.Name) || strings.HasSuffix(q.Name, ".git") || ghsync.Repository("https://github.com/"+q.Login+"/"+q.Name) == "" {
				return s, errors.New("请核对 GitHub 账号及仓库名，仓库名使用英文、数字、点、横线或下划线")
			}
			repo, e = gh(c.ctx, q.Login, q.Name)
			if e != nil {
				return s, e
			}
			if repo != ghsync.Repository("https://github.com/"+q.Login+"/"+q.Name) {
				return s, errors.New("请在 GitHub 核对创建结果，未绑定仓库")
			}
		}
		if repo == "" {
			return s, errors.New("请填写 GitHub HTTPS 仓库地址，不包含账号凭据或查询参数")
		}
		_, e = c.git("remote", "add", "origin", repo)
		if e != nil && q.Action == "create" {
			return s, fmt.Errorf("已创建私有仓库 %s，但本地绑定失败，请刷新后手动关联", repo)
		}
		notice = "已连接 origin，未上传文件。"
	case "stage", "unstage":
		if len(q.Files) == 0 || len(q.Files) > 200 {
			return s, errors.New("每次请选择 1 至 200 项")
		}
		changed := map[string]gitFile{}
		for _, f := range s.Files {
			changed[f.Path] = f
		}
		for _, name := range q.Files {
			f, ok := changed[name]
			if !ok || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:\x00") || q.Action == "stage" && f.Blocked {
				return s, errors.New("存在不允许操作的文件，请检查选择")
			}
		}
		args := []string{"add", "--"}
		if q.Action == "unstage" {
			args = []string{"restore", "--staged", "--"}
			if s.Head == "" {
				args = []string{"rm", "--cached", "--"}
			}
		}
		_, e = c.git(append(args, q.Files...)...)
	case "diff":
		for _, f := range s.Files {
			if f.Blocked && f.Code[0] != '?' && f.Code[0] != ' ' {
				return s, errors.New("请先取消敏感文件的暂存")
			}
		}
		diff, err := c.git("diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-color")
		if err != nil {
			return s, err
		}
		if len(diff) > 256<<10 {
			return s, errors.New("改动超过 256 KiB，请用本机 Git 查看完整差异")
		}
		s.Diff = diff
		return s, nil
	case "commit":
		message := strings.TrimSpace(q.Message)
		if message == "" || len(message) > 1000 || strings.ContainsRune(message, 0) || ghsync.LikelySecret.MatchString(message) {
			return s, errors.New("请检查提交说明，不要填写凭证")
		}
		if s.Branch == "" {
			return s, errors.New("请先切换到本地分支")
		}
		staged := false
		for _, f := range s.Files {
			if f.Code[0] != ' ' && f.Code[0] != '?' {
				if f.Blocked {
					return s, errors.New("暂存区含敏感路径，请先取消暂存")
				}
				staged = true
			}
		}
		if !staged {
			return s, errors.New("请先暂存文件")
		}
		args := []string{"commit", "-m", message}
		if !s.Identity {
			if strings.TrimSpace(q.Author) == "" || !strings.Contains(q.Email, "@") || strings.ContainsAny(q.Author+q.Email, "\r\n<>\x00") || len(q.Author)+len(q.Email) > 400 {
				return s, errors.New("请核对本次提交的署名和邮箱")
			}
			args = append([]string{"-c", "user.name=" + q.Author, "-c", "user.email=" + q.Email}, args...)
		}
		_, e = c.git(args...)
		notice = "本地提交完成，尚未推送。"
	case "pull", "push", "snapshot":
		if s.Other || s.Repo == "" || s.Repo != repo || s.Branch == "" {
			return s, errors.New("请核对 origin 的 GitHub 地址及当前分支")
		}
		if q.Action == "pull" {
			if len(s.Files) > 0 {
				return s, errors.New("工作目录还有改动，请先处理后再拉取")
			}
			e = c.pull("origin", s.Branch)
			notice = "已拉取远端同名分支。"
		} else {
			if !ghsync.ValidCommit(s.Head) {
				return s, errors.New("请先完成本地提交")
			}
			paths, err := c.git("ls-tree", "-rz", "--name-only", s.Head)
			if err != nil {
				return s, err
			}
			for _, name := range strings.Split(paths, "\x00") {
				if ghsync.SensitivePath(name) {
					return s, fmt.Errorf("提交包含可能敏感的路径 %q，已阻止推送", name)
				}
			}
			target := s.Branch
			notice = "已推送 " + s.Head[:12] + " 到 " + target + "。"
			if q.Action == "snapshot" {
				target = "handoff/" + s.Head
				notice = "已发布交接版本，可复制完整提交号用于换设备接续。"
			}
			e = c.push("origin", s.Head, target)
		}
	default:
		return s, errors.New("未知 Git 操作")
	}
	if e != nil {
		return s, e
	}
	s, e = c.status()
	s.Notice = notice
	return s, e
}

func (c checkout) push(remote, sha, branch string) error {
	_, e := c.git("push", "--no-follow-tags", "--recurse-submodules=no", remote, sha+":refs/heads/"+branch)
	return e
}

func (c checkout) pull(remote, branch string) error {
	_, e := c.git("fetch", "--no-tags", "--no-recurse-submodules", remote, "refs/heads/"+branch)
	if e != nil {
		return e
	}
	sha, e := c.git("rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if e != nil || !ghsync.ValidCommit(sha) {
		return errors.New("无法验证远端版本")
	}
	_, e = c.git("merge", "--ff-only", "--no-edit", sha)
	return e
}
