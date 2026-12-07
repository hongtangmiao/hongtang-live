package main

import (
	"math"
	"net/http"
	"sort"
	"time"
	"unicode/utf8"
)

/* ---------------- 上报 ---------------- */

// normTS：客户端给的时间统一成本地时区秒级 ISO；格式不对或比现在晚一天以上就用现在
func normTS(raw any) string {
	now := time.Now().In(loc)
	if !truthy(raw) {
		return isoSec(now)
	}
	t, ok := pyAware(pyStrip(toStr(raw)))
	if !ok {
		return isoSec(now)
	}
	t = t.In(loc)
	if t.Sub(now).Seconds() > 86400 {
		return isoSec(now)
	}
	return isoSec(t)
}

/* 上报的核心逻辑（供 /api/v1/report 调用）。返回 (结果, HTTP 状态, 错误) */

type ingestErr struct {
	code int
	msg  string
}

func (e *ingestErr) Error() string { return e.msg }

func needWriter() *ingestErr {
	if !conf().DaylogWriter {
		return &ingestErr{503, "这台服务器没有开 daylog 写入"}
	}
	return nil
}

func ingestLive(p M, host, name string) (M, *ingestErr) {
	if e := needWriter(); e != nil {
		return nil, e
	}
	if truthy(p["idle"]) {
		ts := isoSec(time.Now().In(loc))
		if truthy(p["ts"]) {
			ts = toStr(p["ts"])
		}
		stored := applyMusic(p, todayKey(), ts)
		setHostIdle(host, true)
		logErr("mark_idle", markIdle(host, name, ts))
		if stored != nil {
			logErr("touch_device", touchDevice(host, name, ts, "", "", stored))
		}
		return M{"ok": true, "idle": true}, nil
	}
	p["host"] = host
	setHostIdle(host, false)
	s := buildSample(dlCfg(), p)
	if err := addSample(s, dInt(dlCfg(), 120, "live", "segment_gap_sec")); err != nil {
		logErr("add_sample", err)
		return nil, &ingestErr{500, "写入失败"}
	}
	if s.URL != "" {
		if lk, _ := liveKey(s.URL); lk != "" {
			logErr("upsert_live", upsertLive(lk, s.Label, s.URL, s.TS))
		}
	}
	stored := applyMusic(p, s.Day, s.TS)
	logErr("touch_device", touchDevice(host, name, s.TS, s.App, s.Label, stored))
	return M{"ok": true, "label": s.Label, "cat": s.Cat}, nil
}

func ingestHealth(p M) (M, *ingestErr) {
	if e := needWriter(); e != nil {
		return nil, e
	}
	values, _ := p["values"].(map[string]any)
	if len(values) == 0 {
		return nil, &ingestErr{400, "values 为空"}
	}
	ts := normTS(p["ts"])
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 40 {
		keys = keys[:40]
	}
	stored := 0
	for _, k := range keys {
		n, ok := pyFloat(values[k])
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			continue
		}
		metric := k
		if utf8.RuneCountInString(metric) > 64 {
			metric = string([]rune(metric)[:64])
		}
		if addHealth(metric, ts, n, "") == nil {
			stored++
		}
	}
	return M{"ok": true, "stored": stored}, nil
}

func writeIngest(w http.ResponseWriter, res M, e *ingestErr) {
	if e != nil {
		writeJSON(w, e.code, M{"ok": false, "error": e.msg})
		return
	}
	writeJSON(w, 200, res)
}

/* ---------------- GET /api/now：新页面「いま / 此刻」一次拿全（原 daylog 首页服务端渲染的那些） ---------------- */

type devView struct {
	Name     string `json:"name"`
	Online   bool   `json:"online"`
	Kind     string `json:"kind,omitempty"`
	Battery  *int   `json:"battery,omitempty"`
	Charging bool   `json:"charging,omitempty"`
}

func devicesView(limit int) []devView {
	out := []devView{}
	db := daylogDB()
	if db == nil {
		return out
	}
	rows, err := db.Query("SELECT host, name, last_seen FROM devices ORDER BY last_seen DESC LIMIT ?", limit)
	if err != nil {
		return out
	}
	defer rows.Close()
	stale := float64(dInt(dlCfg(), 180, "live", "stale_sec"))
	for rows.Next() {
		var host, name, seen string
		if rows.Scan(&host, &name, &seen) != nil {
			continue
		}
		t, ok := pyAware(seen)
		online := ok && time.Since(t).Seconds() < stale
		// 只报心率 / 电量的设备（固定心率设备）不会更新 daylog 的 last_seen：看配对设备最后一次上报
		if !online {
			if rt, rok := deviceSeenByHost(host); rok && time.Since(rt).Seconds() < stale*2 {
				online = true
			}
		}
		v := devView{Name: or(name, host), Online: online}
		if kind, bat := deviceByHost(host); kind != "" {
			v.Kind = kind
			if bat != nil {
				lv := bat.Level
				v.Battery, v.Charging = &lv, bat.Charging
			}
		}
		out = append(out, v)
	}
	return out
}

func pollSeconds() int {
	n := dInt(dlCfg(), 10, "live", "poll_sec")
	if n < 5 {
		n = 5
	}
	return n
}

func handleNow(w http.ResponseWriter, r *http.Request) {
	countViewer(w, r)
	admin := isAdmin(r)
	target := pickDay(r)
	today := todayKey()
	isToday := target == today
	view := currentView()
	stale, _ := view["stale"].(bool)
	totals := dayTotals(target)
	cats := []M{}
	for i, c := range totals.Cats {
		if i >= 6 {
			break
		}
		sec := c["sec"].(int64)
		cats = append(cats, M{"name": c["name"], "sec": sec, "dur": fmtMin(float64(sec)), "color": catColor(toStr(c["name"]))})
	}
	prev, next := "", ""
	if admin {
		prev, next = neighbourDays(target, today)
	}
	out := M{
		"ok": true, "day": target, "today": today, "is_today": isToday, "admin": admin,
		"prev": prev, "next": next, "owner": dOwner(),
		"apps":  appsPayload(appTotals(target), isToday && !stale),
		"total": fmtMin(float64(totals.Total)), "total_sec": totals.Total, "app_count": totals.Apps,
		"cats": cats, "devices": devicesView(4), "viewers": viewers(300),
		"poll": pollSeconds(), "media": []M{}, "health": nil,
	}
	if isToday {
		out["view"] = view
		out["face"] = faceForView(view)
		out["stale"] = stale
		out["media"] = buildMedia()
		if healthPublic() {
			if h := healthView(); len(h) > 0 {
				out["health"] = h
			}
		}
	} else {
		out["view"] = nil
		out["face"] = "ฅ(・ω・ )"
		out["stale"] = true
		if admin {
			if rep := getReport(target); rep != nil {
				out["has_report"] = true
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, out)
}
