package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"handoff.local/demo/internal/wire"
)

// The browser selects only a task and batch. Local paths and the list of
// authorized outputs are never supplied by a page or by an Agent.
type batch struct {
	ID, Run, KitUpdated string
	Version             int
}
type deviceReply struct {
	Files    map[string]string
	Writable []string
	Seq      int
	Done     bool
	Error    string
}
type deviceMirror struct {
	mu sync.Mutex
	batch
	dir, proof, url, host string
	client                *http.Client
	headers               http.Header
	seq                   int
	names                 []string
	last                  map[string]string
	checked               time.Time
	timer                 *time.Timer
}

func (m *deviceMirror) send(ctx context.Context, action string, files map[string]string) (deviceReply, error) {
	var out deviceReply
	data, _ := json.Marshal(struct {
		batch
		Action, Device string
		Seq            int
		Files          map[string]string
	}{m.batch, action, m.proof, m.seq, files})
	req, err := http.NewRequestWithContext(ctx, "POST", m.url, bytes.NewReader(data))
	if err != nil {
		return out, err
	}
	req.Header = m.headers.Clone()
	req.Host = m.host
	res, err := m.client.Do(req)
	if err != nil {
		return out, errors.New("暂时无法连接协调服务，请检查网络")
	}
	defer res.Body.Close()
	err = json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&out)
	if res.StatusCode != 200 || err != nil || out.Error != "" {
		if out.Error != "" {
			return out, errors.New(out.Error)
		}
		return out, errors.New("交接授权已变化，请重新打开任务")
	}
	return out, nil
}

func (m *deviceMirror) start(ctx context.Context, resume bool) error {
	parent := filepath.Dir(m.dir)
	key := filepath.Join(parent, "device.key")
	data, e := os.ReadFile(key)
	if os.IsNotExist(e) && !resume {
		if _, err := m.send(ctx, "status", nil); err != nil {
			return err
		}
		if err := os.MkdirAll(parent, 0700); err != nil {
			return err
		}
		data = make([]byte, 32)
		rand.Read(data)
		f, err := os.OpenFile(key, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, e = f.Write(data)
		if closeErr := f.Close(); e == nil {
			e = closeErr
		}
	}
	if e != nil || len(data) != 32 {
		return errors.New("本机没有该批次，请到原设备接续，或备份后重建目录")
	}
	m.proof = hex.EncodeToString(data)
	reply, err := m.send(ctx, "mount", nil)
	if err != nil {
		return err
	}
	if reply.Files["TASK.md"] == "" || len(reply.Writable) == 0 {
		return errors.New("未收到完整交接文件，请检查协调服务版本")
	}
	if _, err = os.Lstat(m.dir); os.IsNotExist(err) {
		tmp, err := os.MkdirTemp(parent, "prepare-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		root, err := os.OpenRoot(tmp)
		if err != nil {
			return err
		}
		err = wire.Materialize(root, reply.Files)
		root.Close()
		if err != nil {
			return err
		}
		if err = os.Rename(tmp, m.dir); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	m.names = reply.Writable
	m.seq = reply.Seq
	m.last = map[string]string{}
	for _, name := range m.names {
		m.last[name] = reply.Files[name]
	}
	m.checked = time.Now()
	return nil
}

func (m *deviceMirror) flush(ctx context.Context, verify bool) (bool, error) {
	if verify || time.Since(m.checked) > time.Minute {
		out, err := m.send(ctx, "check-device", nil)
		if err != nil {
			return false, err
		}
		m.checked = time.Now()
		m.seq = out.Seq
	}
	st, e := os.Lstat(m.dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return false, errors.New("本机交接目录已移动，请备份后重建目录")
	}
	root, err := os.OpenRoot(m.dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	task, err := root.Open("TASK.md")
	if err != nil {
		return false, errors.New("本机缺少 TASK.md，请备份后重建目录")
	}
	info, err := task.Stat()
	task.Close()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false, errors.New("无法读取本机 TASK.md，请备份后重建目录")
	}
	files, err := wire.Load(root, m.names)
	if err != nil {
		return false, err
	}
	if maps.Equal(files, m.last) {
		return false, nil
	}
	reply, err := m.send(ctx, "publish-device", files)
	if err != nil {
		return false, err
	}
	m.seq = reply.Seq
	m.last = files
	return reply.Done, nil
}

func deviceHandoff(tr http.RoundTripper, server, base string) http.Handler {
	client := &http.Client{Transport: tr, Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var active sync.Map
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(code int, msg string) {
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		cookie, err := r.Cookie(cookieName)
		tag := r.Header.Get("X-Handoff-Session")
		if err != nil || tag == "" || r.Method != "POST" || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Content-Type") != "application/json" {
			fail(403, "请在本机工作台打开任务")
			return
		}
		var q struct {
			batch
			Action string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.ID == "" || len(q.Run) != 20 || (q.Action != "open" && q.Action != "resume") {
			fail(400, "请检查交接批次")
			return
		}
		if base == "" {
			fail(500, "无法定位本机用户目录")
			return
		}
		key := sha256.Sum256([]byte(server + "\x00" + q.ID + "\x00" + q.Run))
		dir := filepath.Join(base, hex.EncodeToString(key[:16]), "work")
		h := http.Header{}
		for _, k := range []string{"Content-Type", "Origin", "X-Handoff-Session"} {
			h.Set(k, r.Header.Get(k))
		}
		h.Set("Cookie", cookie.String())
		raw, _ := active.LoadOrStore(key, &deviceMirror{batch: q.batch, dir: dir, client: client, host: r.Host, url: server + "/api/file-handoff"})
		m := raw.(*deviceMirror)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.batch != q.batch {
			fail(409, "任务版本已变化，请刷新")
			return
		}
		// Only replace an active session after the coordinator authorizes it.
		old := m.headers
		m.headers = h
		started := m.names != nil
		if !started {
			if err = m.start(r.Context(), q.Action == "resume"); err != nil {
				active.CompareAndDelete(key, m)
				fail(409, err.Error())
				return
			}
		}
		done, err := m.flush(r.Context(), started)
		if err != nil {
			if old != nil {
				m.headers = old
			} else {
				active.CompareAndDelete(key, m)
			}
			fail(409, err.Error())
			return
		}
		if done {
			if m.timer != nil {
				m.timer.Stop()
			}
			active.CompareAndDelete(key, m)
			fail(409, "已回交，请刷新查看待验收版本")
			return
		}
		if m.timer == nil {
			tick := func() {
				m.mu.Lock()
				defer m.mu.Unlock()
				if current, _ := active.Load(key); current != m {
					return
				}
				done, err := m.flush(context.Background(), false)
				if done || err != nil && time.Since(m.checked) > 3*time.Minute {
					active.CompareAndDelete(key, m)
					m.timer = nil
					return
				}
				m.timer.Reset(4 * time.Second)
			}
			m.timer = time.AfterFunc(4*time.Second, tick)
		}
		json.NewEncoder(w).Encode(map[string]string{"path": filepath.Join(dir, "TASK.md")})
	})
}
