// Package localworkspace manages read-only, device-local project associations.
// An absolute path can only come from the system picker, never a request.
package localworkspace

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"handoff.local/demo/internal/localfolder"
)

type Manager struct {
	dir      string
	pick     func(string, string, string) (string, error)
	scanSlot sync.Mutex
	mu       sync.Mutex
	pending  map[string]preview
}
type binding struct {
	Root     string `json:"root"`
	Identity string `json:"identity"`
	Revision string `json:"revision"`
}
type preview struct {
	folder                    binding
	user, tag, project, prior string
	expires                   time.Time
}
type request struct {
	Action, ProjectID, Ticket, Revision string
}
type response struct {
	Root      string  `json:"root,omitempty"`
	Revision  string  `json:"revision,omitempty"`
	Ticket    string  `json:"ticket,omitempty"`
	Invalid   bool    `json:"invalid,omitempty"`
	Cancelled bool    `json:"cancelled,omitempty"`
	Scan      *report `json:"scan,omitempty"`
	Error     string  `json:"error,omitempty"`
}

func key(a, b string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(a+"\x00"+b))) }
func New(scope string) *Manager {
	m := &Manager{pick: localfolder.Pick, pending: make(map[string]preview)}
	base, e := os.UserCacheDir()
	wd, err := os.Getwd()
	if runtime.GOOS == "windows" && e == nil && err == nil {
		m.dir = filepath.Join(base, "Workspace", "Folders", key(wd, scope))
	}
	return m
}

func (b binding) valid() bool {
	if !localfolder.Valid(b.Root) {
		return false
	}
	id, err := localfolder.Identity(b.Root)
	return err == nil && b.Identity == id
}

func load(file string) (binding, error) {
	var b binding
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil || json.Unmarshal(data, &b) != nil || b.Root == "" || b.Identity == "" || b.Revision == "" {
		return binding{}, errors.New("invalid workspace")
	}
	return b, nil
}
func save(file string, b binding) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".binding-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(b)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), file)
}

func (m *Manager) Serve(w http.ResponseWriter, r *http.Request, authorize func(string) (string, string)) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	send := func(code int, v response) { w.WriteHeader(code); json.NewEncoder(w).Encode(v) }
	fail := func(code int, msg string) { send(code, response{Error: msg}) }
	host, _, _ := net.SplitHostPort(r.Host)
	tag := r.Header.Get("X-Handoff-Session")
	if r.Method != "POST" || (host != "127.0.0.1" && host != "localhost") || r.Header.Get("Origin") != "http://"+r.Host || tag == "" || r.Header.Get("Content-Type") != "application/json" {
		fail(403, "请从本机工作台管理目录")
		return
	}
	var q request
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || strings.ContainsRune(q.ProjectID, 0) || len(q.ProjectID) > 256 || q.ProjectID == "" && q.Action != "pick" {
		fail(400, "请检查工作区参数")
		return
	}
	project := q.ProjectID
	if project == "" {
		project = "default"
	} // existing public project for an authenticated creation preview
	user, verified := authorize(project)
	if user == "" || verified != tag {
		fail(403, "登录已变化或无权访问该项目")
		return
	}
	if m.dir == "" {
		fail(503, "请使用本机 Windows 客户端管理目录")
		return
	}
	file := filepath.Join(m.dir, key(user, q.ProjectID)+".json")
	m.mu.Lock()
	defer m.mu.Unlock()
	for token, p := range m.pending {
		if !time.Now().Before(p.expires) {
			delete(m.pending, token)
		}
	}
	var b binding
	var err error
	if q.ProjectID != "" {
		b, err = load(file)
	}
	if err != nil {
		if q.Action == "disconnect" && q.Revision == "" && os.Remove(file) == nil {
			send(200, response{})
			return
		}
		fail(409, "本机记录损坏，请先清除记录")
		return
	}
	stale := func() { fail(409, "目录或关联已变化，请重新打开项目配置核对目录") }
	switch q.Action {
	case "status":
		send(200, response{Root: b.Root, Revision: b.Revision, Invalid: b.Root != "" && !b.valid()})
	case "disconnect":
		if b.Revision == "" || b.Revision != q.Revision {
			stale()
			return
		}
		if os.Remove(file) != nil {
			fail(409, "无法移除本机记录")
			return
		}
		send(200, response{})
	case "bind":
		p, ok := m.pending[q.Ticket]
		if !ok || p.user != user || p.tag != tag || p.project != "" && p.project != q.ProjectID {
			fail(409, "选择已失效，请重新选择目录")
			return
		}
		delete(m.pending, q.Ticket)
		if p.prior != b.Revision || !p.folder.valid() {
			stale()
			return
		}
		if save(file, p.folder) != nil {
			fail(500, "无法保存本机目录关联")
			return
		}
		send(200, response{Root: p.folder.Root, Revision: p.folder.Revision})
	case "pick", "refresh":
		if b.Revision != q.Revision {
			stale()
			return
		}
		picking := q.Action == "pick"
		if !m.scanSlot.TryLock() {
			fail(409, "本机正在选择或识别目录，请稍后再试")
			return
		}
		defer m.scanSlot.Unlock()
		if !picking && b.Root == "" {
			stale()
			return
		}
		prior := b.Revision
		// Keep status and disconnect available during the native dialog and scan.
		var result *report
		var who, current string
		func() {
			m.mu.Unlock()
			defer m.mu.Lock()
			if picking {
				path, e := m.pick(fmt.Sprintf("为 %q 选择项目工作区（只读）", user), "选择并识别", b.Root)
				err = e
				b = binding{Root: path, Revision: rand.Text()}
				if err != nil || path == "" {
					return
				}
				if localfolder.Valid(path) {
					b.Identity, _ = localfolder.Identity(path)
				}
			}
			if b.valid() && r.Context().Err() == nil {
				result = scan(r.Context(), b)
			}
			who, current = authorize(project)
		}()
		if err != nil {
			fail(500, "无法打开系统目录选择器")
			return
		}
		if b.Root == "" {
			send(200, response{Cancelled: true})
			return
		}
		if r.Context().Err() != nil || who != user || current != tag {
			fail(403, "登录已变化或无权访问该项目")
			return
		}
		if result == nil || !b.valid() {
			fail(409, "目录不可读或已变化，请选择本机普通项目文件夹，避开磁盘根目录和链接")
			return
		}
		if now, e := load(file); e != nil || now.Revision != prior {
			stale()
			return
		}
		out := response{Root: b.Root, Revision: b.Revision, Scan: result}
		if picking {
			if len(m.pending) >= 64 {
				fail(429, "待确认的目录过多，请稍后重试")
				return
			}
			out.Ticket = rand.Text()
			m.pending[out.Ticket] = preview{b, user, tag, q.ProjectID, prior, time.Now().Add(15 * time.Minute)}
		}
		send(200, out)
	default:
		fail(400, "未知工作区操作")
	}
}
