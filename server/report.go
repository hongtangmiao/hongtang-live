package main

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

/*
 * 日报流水线：
 *   data/inbox/*.json（ActivityWatch 导出）→ 聚合 → DeepSeek → reports 表 + data/reports/*.md → Telegram
 */

var runLock sync.Mutex // 手动任务和定时任务共用，防止同一份日报并发生成、重复推送

func dataPath(parts ...string) string { return filepath.Join(append([]string{dataDir}, parts...)...) }

/* ---------------- 日志：写到 data/logs/app.log ---------------- */

var dlLogMu sync.Mutex

func dlLog(msg string) {
	line := "[" + time.Now().In(loc).Format("2006-01-02 15:04:05") + "] " + msg
	log.Print("[report] " + msg)
	if dataDir == "" {
		return
	}
	dlLogMu.Lock()
	defer dlLogMu.Unlock()
	p := dataPath("logs", "app.log")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}

/* ---------------- reports 表 ---------------- */

type report struct {
	Day       string
	Stats     *OM
	Analysis  *OM
	Markdown  string
	CreatedAt string
	TGSent    bool
}

func saveReport(day string, stats, analysis *OM, md string) error {
	db, err := requireDB()
	if err != nil {
		return err
	}
	dlWriteMu.Lock()
	defer dlWriteMu.Unlock()
	_, err = db.Exec("INSERT INTO reports(day, stats, analysis, markdown, created_at) VALUES (?,?,?,?,?) "+
		"ON CONFLICT(day) DO UPDATE SET stats=excluded.stats, analysis=excluded.analysis, markdown=excluded.markdown, created_at=excluded.created_at",
		day, pyDumps(stats, -1), pyDumps(orEmptyOM(analysis), -1), md, naiveNow())
	return err
}

func orEmptyOM(o *OM) *OM {
	if o == nil {
		return NewOM()
	}
	return o
}

func getReport(day string) *report {
	db := appDB()
	if db == nil {
		return nil
	}
	var r report
	var st, an string
	var tg int
	if db.QueryRow("SELECT day, stats, analysis, markdown, created_at, telegram_sent FROM reports WHERE day=?", day).
		Scan(&r.Day, &st, &an, &r.Markdown, &r.CreatedAt, &tg) != nil {
		return nil
	}
	r.TGSent = tg != 0
	if v, err := pyLoads([]byte(st)); err == nil {
		r.Stats, _ = v.(*OM)
	}
	if v, err := pyLoads([]byte(an)); err == nil {
		r.Analysis, _ = v.(*OM)
	}
	if r.Stats == nil {
		r.Stats = NewOM()
	}
	if r.Analysis == nil {
		r.Analysis = NewOM()
	}
	return &r
}

type reportRow struct {
	Day       string `json:"day"`
	CreatedAt string `json:"created_at"`
	TGSent    bool   `json:"telegram_sent"`
}

func listReports(limit int) []reportRow {
	out := []reportRow{}
	db := appDB()
	if db == nil {
		return out
	}
	rows, err := db.Query("SELECT day, substr(created_at,1,16), telegram_sent FROM reports ORDER BY day DESC LIMIT ?", limit)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r reportRow
		var tg int
		if rows.Scan(&r.Day, &r.CreatedAt, &tg) == nil {
			r.TGSent = tg != 0
			out = append(out, r)
		}
	}
	return out
}

func markTelegram(day string, ok bool) {
	db, err := requireDB()
	if err != nil {
		return
	}
	dlWriteMu.Lock()
	defer dlWriteMu.Unlock()
	v := 0
	if ok {
		v = 1
	}
	_, _ = db.Exec("UPDATE reports SET telegram_sent=? WHERE day=?", v, day)
}

// listUnsentDailyReports：查找最近 maxDays 天内已生成 AI 分析但尚未推送 Telegram 的日报日期（按日期升序）
func listUnsentDailyReports(maxDays int) []string {
	out := []string{}
	db := appDB()
	if db == nil {
		return out
	}
	if maxDays <= 0 {
		maxDays = 3
	}
	today := todayKey()
	cutoff := time.Now().In(loc).AddDate(0, 0, -maxDays).Format("2006-01-02")
	rows, err := db.Query("SELECT day, analysis FROM reports WHERE telegram_sent=0 AND day >= ? AND day < ? ORDER BY day ASC", cutoff, today)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var day, an string
		if rows.Scan(&day, &an) != nil {
			continue
		}
		if v, err := pyLoads([]byte(an)); err == nil {
			if o, ok := v.(*OM); ok && pyTruthy(o) {
				out = append(out, day)
			}
		}
	}
	return out
}

/* ---------------- 当天听过的歌 / 身体数据 ---------------- */

func musicOfDay(day string) []any {
	out := []any{}
	db := appDB()
	if db == nil {
		return out
	}
	rows, err := db.Query("SELECT title, artist, album, cover, url, first_ts, last_ts, plays, dur FROM music WHERE day=? ORDER BY last_ts ASC", day)
	hasDur := err == nil
	if err != nil {
		rows, err = db.Query("SELECT title, artist, album, cover, url, first_ts, last_ts, plays FROM music WHERE day=? ORDER BY last_ts ASC", day)
		if err != nil {
			return out
		}
	}
	defer rows.Close()
	for rows.Next() {
		var t, a, al, c, u, f, l sql.NullString
		var plays, dur sql.NullInt64
		if hasDur {
			if rows.Scan(&t, &a, &al, &c, &u, &f, &l, &plays, &dur) != nil {
				continue
			}
		} else if rows.Scan(&t, &a, &al, &c, &u, &f, &l, &plays) != nil {
			continue
		}
		p := plays.Int64
		if p < 1 {
			p = 1
		}
		minutes := musicMinutes(f.String, l.String, p, dur.Int64)
		out = append(out, NewOM("title", t.String, "artist", a.String, "album", al.String, "cover", c.String, "url", u.String,
			"first_ts", f.String, "last_ts", l.String, "plays", p, "minutes", minutes))
	}
	return out
}

var healthLabels = [][2]string{
	{"sleep_duration", "睡眠时长(分钟)"}, {"sleep_score", "睡眠得分"}, {"deep_sleep_min", "深睡(分钟)"},
	{"sleep_avg_hrv", "睡眠HRV(ms)"}, {"resting_heart_rate", "静息心率(bpm)"}, {"stress", "压力(0-100，越低越松)"},
	{"body_weight", "体重(kg)"},
}

// healthBrief：当天每个指标的最新值翻成人话（给模型和日报用）
func healthBrief(day string) *OM {
	out := NewOM()
	db := appDB()
	if db == nil {
		return out
	}
	endBound := day + "T23:59:59Z"
	if dt, err := time.Parse("2006-01-02", day); err == nil {
		endBound = dt.AddDate(0, 0, 1).Format("2006-01-02") + "T00:00:00"
	}
	rows, err := db.Query("SELECT metric, value FROM health_metrics WHERE ts >= ? AND ts < ? ORDER BY ts ASC", day+"T00:00:00", endBound)
	if err != nil {
		return out
	}
	latest := map[string]float64{}
	for rows.Next() {
		var m string
		var v float64
		if rows.Scan(&m, &v) == nil {
			latest[m] = v
		}
	}
	rows.Close()
	for _, l := range healthLabels {
		if v, ok := latest[l[0]]; ok {
			out.Set(l[1], pyRoundN(v, 1))
		}
	}
	return out
}
