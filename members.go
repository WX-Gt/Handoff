package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"handoff.local/demo/internal/agentcli"
	"handoff.local/demo/internal/wire"
)

// Device sessions and leases live only for this server incarnation. All
// transitions that affect the team board are serialized by App.mu.
type runnerHub struct {
	Address, Pin string
	codes        map[string]invitation
	devices      map[string]*device
	runs         map[string]*lease
}
type invitation struct {
	user, project string
	expires       time.Time
}
type device struct {
	invitation
	Name   string
	Seen   time.Time
	Agents map[string]agentcli.Check
}
type lease struct {
	key, device, signature string
	until                  time.Time
	checking               bool
}
type memberStats struct {
	Name                                                         string
	Profile                                                      wire.Profile
	Device                                                       *device
	Online                                                       bool
	Load, Running, Review, Delivered, FirstPass, Returns, Merged int
}

func (a *App) profile(project, user string, p wire.Profile) error {
	p.Skills = strings.TrimSpace(p.Skills)
	p.Availability = strings.TrimSpace(p.Availability)
	if len([]rune(p.Skills)) > 160 || len([]rune(p.Availability)) > 120 || p.Capacity < 0 || p.Capacity > 100 || likelySecret.MatchString(p.Skills+p.Availability) {
		return errors.New("请核对专长、时间和并行任务上限，移除敏感信息")
	}
	data, _ := json.Marshal(p)
	_, err := a.db.query("INSERT OR REPLACE INTO member_profiles(project,name,profile) VALUES(?,?,?)", project, user, string(data))
	return err
}
func (a *App) membersAPI(w http.ResponseWriter, r *http.Request, user string) {
	var q struct {
		Action, ProjectID, Name string
		Profile                 wire.Profile
	}
	fail := func(msg string) { jsonOut(w, 409, map[string]string{"error": msg}) }
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.ProjectID == "" {
		fail("请选择项目")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p, e := a.project(q.ProjectID)
	if e != nil || user == "" || !p.allows(user) {
		fail("项目不可用")
		return
	}
	h := &a.runners
	switch q.Action {
	case "invite":
		if h.Address == "" {
			fail("尚未启用团队 Runner 服务")
			return
		}
		for k, c := range h.codes {
			if c.user == user && c.project == p.ID {
				delete(h.codes, k)
			}
		}
		code := token()[:32]
		h.codes[digest(code)] = invitation{user, p.ID, time.Now().Add(5 * time.Minute)}
		jsonOut(w, 200, map[string]string{"code": code})
		return
	case "revoke":
		if q.Name != user && a.manager(p) != user {
			fail("仅本人或项目管理员可断开连接")
			return
		}
		for k, c := range h.codes {
			if c.user == q.Name && c.project == p.ID {
				delete(h.codes, k)
			}
		}
		for k, d := range h.devices {
			if d.user == q.Name && d.project == p.ID {
				delete(h.devices, k)
			}
		}
		a.sweepRunners(time.Now())
	case "save":
		if e = a.profile(p.ID, user, q.Profile); e != nil {
			fail(e.Error())
			return
		}
	case "list":
	default:
		fail("未知操作")
		return
	}
	stats := map[string]*memberStats{}
	rows, err := a.db.query("SELECT name FROM users ORDER BY rowid")
	if err != nil {
		fail("成员读取失败")
		return
	}
	for _, row := range rows {
		name := string(row)
		if p.allows(name) {
			stats[name] = &memberStats{Name: name}
		}
	}
	profiles, err := a.db.query("SELECT json_array(name,profile) FROM member_profiles WHERE project=?", p.ID)
	if err != nil {
		fail("资料读取失败")
		return
	}
	for _, b := range profiles {
		var pair [2]string
		if json.Unmarshal(b, &pair) == nil && stats[pair[0]] != nil {
			json.Unmarshal([]byte(pair[1]), &stats[pair[0]].Profile)
		}
	}
	for _, d := range h.devices {
		if s := stats[d.user]; s != nil && d.project == p.ID {
			s.Device = d
			s.Online = time.Since(d.Seen) < 45*time.Second && time.Now().Before(d.expires)
		}
	}
	a.board.RLock()
	for _, row := range a.board.rows {
		s := stats[row.Owner]
		if row.ProjectID != p.ID || s == nil || row.ID == row.DispatchID {
			continue
		}
		s.Returns += row.Returns
		if row.Status == "delivered" {
			s.Delivered++
			if row.Returns == 0 {
				s.FirstPass++
			}
			if row.MergedAt != "" {
				s.Merged++
			}
		} else {
			s.Load++
			if row.Status == "running" {
				s.Running++
			}
			if row.Status == "review" {
				s.Review++
			}
		}
	}
	a.board.RUnlock()
	list := make([]*memberStats, 0, len(stats))
	for _, s := range stats {
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Online != list[j].Online {
			return list[i].Online
		}
		return list[i].Name < list[j].Name
	})
	jsonOut(w, 200, map[string]any{"members": list, "address": h.Address, "pin": h.Pin})
}
