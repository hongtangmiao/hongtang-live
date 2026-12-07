package main

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestApplyMusicBlocksXVideos(t *testing.T) {
	setupDL(t, false)
	// 假网易云搜索：返回《晚安》（颜人中）和《Lemon》（米津玄師，带别名/译名）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.RawQuery, "%E6%99%9A%E5%AE%89") {
			_, _ = io.WriteString(w, `{"result":{"songs":[{"id":12345,"name":"晚安","ar":[{"name":"颜人中"}],"al":{"name":"晚安","picUrl":"http://p1.music.126.net/cover.jpg"}}]}}`)
			return
		}
		if strings.Contains(r.URL.RawQuery, "Lemon") {
			_, _ = io.WriteString(w, `{"result":{"songs":[{"id":54321,"name":"Lemon","ar":[{"name":"米津玄師","alias":["Kenshi Yonezu"],"tns":["米津玄师"]}],"al":{"name":"Lemon","picUrl":"http://p1.music.126.net/lemon.jpg"}}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"result":{"songs":[]}}`)
	}))
	defer srv.Close()
	c := cloneConfig(conf())
	asM(c.Daylog["music"])["api_base"] = srv.URL
	setConfig(c)
	musicCacheMu.Lock()
	musicCache = map[string]struct {
		at       time.Time
		v        M
		artistOK bool
	}{}
	musicCacheMu.Unlock()

	d, ts := "2026-12-08", "2026-12-08T10:00:00+08:00"
	// 1. 手机 X App（com.twitter.android）与国际版 TikTok（com.zhiliaoapp.musically）直接拦截
	res := applyMusic(M{"music": M{"playing": true, "title": "晚安", "artist": "颜人中", "source": "com.twitter.android"}}, d, ts)
	if res == nil || *res != "" {
		t.Errorf("X App 视频应被拦截: %v", res)
	}
	res = applyMusic(M{"music": M{"playing": true, "title": "晚安", "artist": "颜人中", "source": "com.zhiliaoapp.musically"}}, d, ts)
	if res == nil || *res != "" {
		t.Errorf("TikTok 国际版应被拦截: %v", res)
	}
	// 2. Chrome 网页看 X（album 为普通值，真正走 p["url"] 分支拦截）
	res = applyMusic(M{
		"app":   "chrome.exe",
		"url":   "https://x.com/someone/status/1",
		"music": M{"playing": true, "title": "晚安", "artist": "颜人中", "album": "Web", "source": "chrome"},
	}, d, ts)
	if res == nil || *res != "" {
		t.Errorf("浏览器 x.com URL 应被拦截: %v", res)
	}
	// 3. Chrome 网页看 X（无 URL 但窗口标题带 / X），直接拦截
	res = applyMusic(M{
		"app":   "chrome.exe",
		"title": "某条推文 / X - Google Chrome",
		"music": M{"playing": true, "title": "晚安", "artist": "颜人中", "album": "某个专辑", "source": "chrome"},
	}, d, ts)
	if res == nil || *res != "" {
		t.Errorf("浏览器 X 标题应被拦截: %v", res)
	}
	// 4. Chrome 网页推文短标题撞歌名《晚安》，但作者是 @random_user（歌手不匹配），应拦截
	res = applyMusic(M{
		"app":   "chrome.exe",
		"music": M{"playing": true, "title": "晚安", "artist": "@random_user", "album": "Web", "source": "chrome"},
	}, d, ts)
	if res == nil || *res != "" {
		t.Errorf("浏览器撞歌名但歌手不匹配应被拦截: %v", res)
	}
	// 5. Chrome 单字符账号名 @e 不应误命中 Kenshi Yonezu
	res = applyMusic(M{
		"app":   "chrome.exe",
		"music": M{"playing": true, "title": "Lemon", "artist": "@e", "album": "Web", "source": "chrome"},
	}, d, ts)
	if res == nil || *res != "" {
		t.Errorf("单字符账号名不应误命中歌手: %v", res)
	}
	// 6. Chrome 真正听网易云网页版：歌名和歌手译名/别名都匹配，正常入库
	res = applyMusic(M{
		"app":   "chrome.exe",
		"url":   "https://music.163.com/#/song?id=54321",
		"music": M{"playing": true, "title": "Lemon", "artist": "Kenshi Yonezu", "album": "Lemon", "source": "chrome"},
	}, d, ts)
	if res == nil || !strings.Contains(*res, `"song_id":54321`) {
		t.Errorf("浏览器正常听歌（别名匹配）应入库: %v", res)
	}
	// 7. 已知音乐软件（folia.exe / tidal / navidrome）播网易云搜不到的本地曲，照样入库不误杀
	for _, src := range []string{"folia.exe", "com.aspiro.tidal", "navidrome"} {
		res = applyMusic(M{
			"music": M{"playing": true, "title": "未收录同人曲", "artist": "某社团", "source": src},
		}, d, ts)
		if res == nil || !strings.Contains(*res, "未收录同人曲") {
			t.Errorf("已知音乐软件 %s 应放行: %v", src, res)
		}
	}
	var cnt int
	_ = daylogDB().QueryRow("SELECT COUNT(*) FROM music WHERE day=?", d).Scan(&cnt)
	eq(t, "只写入 2 首真正音乐", cnt, 2)
}
