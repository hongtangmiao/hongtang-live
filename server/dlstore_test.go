package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestAddSampleOutOfOrderIgnored(t *testing.T) {
	setupDL(t, false)
	d := "2026-10-01"
	addS(t, d, d+"T10:00:00+08:00", "code", "在用 VS Code", "在用 VS Code", "写代码", "")
	addS(t, d, d+"T10:01:00+08:00", "code", "在用 VS Code", "在用 VS Code", "写代码", "")
	// 乱序旧时间戳（10:00:30 < 10:01:00）：应直接丢弃，不插入新行也不回退 currentRow
	addS(t, d, d+"T10:00:30+08:00", "chrome", "在用 Chrome", "在用 Chrome", "浏览", "")

	var cnt int
	_ = daylogDB().QueryRow("SELECT COUNT(*) FROM live WHERE day=?", d).Scan(&cnt)
	eq(t, "乱序旧样本不插新行", cnt, 1)
	cur := currentRow()
	if cur == nil || cur.App != "code" || cur.EndTS != d+"T10:01:00+08:00" {
		t.Fatalf("currentRow 不应被旧样本回退: %+v", cur)
	}
	var dur int64
	_ = daylogDB().QueryRow("SELECT dur FROM live WHERE id=?", cur.ID).Scan(&dur)
	eq(t, "dur 保持 60s", dur, int64(60))
}

func TestAppTotalsHistoryNoPhantom300s(t *testing.T) {
	setupDL(t, false)
	d := "2026-10-01" // 历史日期
	addS(t, d, d+"T10:00:00+08:00", "code", "在用 VS Code", "在用 VS Code", "写代码", "")
	addS(t, d, d+"T10:00:30+08:00", "code", "在用 VS Code", "在用 VS Code", "写代码", "")
	apps := appTotals(d)
	eq(t, "历史日期应用数", len(apps), 1)
	eq(t, "历史日期最后一条不补 300s", apps[0].Total, int64(30))
}

func TestAddMusicOutOfOrderAndLegacyNoDur(t *testing.T) {
	setupDL(t, false)
	d := "2026-12-03"
	song := M{"title": "BOOM", "artist": "Evil Neuro"}
	_ = addMusic(d, d+"T10:00:00+08:00", song)
	_ = addMusic(d, d+"T10:01:00+08:00", song)
	// 乱序旧时间戳（10:00:20 < 10:01:00）：丢弃，不改 last_ts / plays / dur
	_ = addMusic(d, d+"T10:00:20+08:00", song)
	var last string
	var plays, dur int64
	_ = daylogDB().QueryRow("SELECT last_ts, plays, dur FROM music WHERE day=? AND title=?", d, "BOOM").Scan(&last, &plays, &dur)
	eq(t, "last_ts 未回退", last, d+"T10:01:00+08:00")
	eq(t, "plays 未误增", plays, int64(1))
	eq(t, "dur 未变", dur, int64(60))

	// 旧库无 dur 列（只读模式降级路径）
	oldPath := filepath.Join(t.TempDir(), "legacy.db")
	rawDB, err := sql.Open("sqlite", "file:"+oldPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rawDB.Exec(`CREATE TABLE music (day TEXT NOT NULL, title TEXT NOT NULL, artist TEXT NOT NULL DEFAULT '',
		album TEXT NOT NULL DEFAULT '', song_id INTEGER NOT NULL DEFAULT 0, cover TEXT NOT NULL DEFAULT '',
		url TEXT NOT NULL DEFAULT '', first_ts TEXT NOT NULL, last_ts TEXT NOT NULL, plays INTEGER NOT NULL DEFAULT 1,
		PRIMARY KEY (day, title, artist));`)
	if err != nil {
		t.Fatal(err)
	}
	today := todayKey()
	_, err = rawDB.Exec("INSERT INTO music VALUES (?,?,?,?,?,?,?,?,?,?)",
		today, "OldSong", "Artist", "", 0, "", "", today+"T08:00:00+08:00", today+"T14:00:00+08:00", 2)
	if err != nil {
		t.Fatal(err)
	}
	_ = rawDB.Close()

	c := cloneConfig(conf())
	c.DaylogDB = oldPath
	c.DaylogWriter = false
	setConfig(c)
	resetDaylogDB()
	t.Cleanup(resetDaylogDB)

	ms := musicOfDay(today)
	eq(t, "无 dur 列时 musicOfDay 正常降级", len(ms), 1)
	eq(t, "无 dur 列按单次最多 5 分钟封顶", ms[0].(*OM).G("minutes"), int64(10))

	hist := musicHistory()
	if hist == nil {
		t.Fatal("无 dur 列时 musicHistory 不应返回 nil")
	}
	eq(t, "musicHistory 读到今日曲目", toNum(asM(hist["stats"])["todaySongs"]), 1.0)
	eq(t, "musicHistory 分钟数封顶", toNum(asM(hist["stats"])["todayMinutes"]), 10.0)
}
