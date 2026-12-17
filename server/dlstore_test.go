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
	_ = appDB().QueryRow("SELECT COUNT(*) FROM live WHERE day=?", d).Scan(&cnt)
	eq(t, "乱序旧样本不插新行", cnt, 1)
	cur := currentRow()
	if cur == nil || cur.App != "code" || cur.EndTS != d+"T10:01:00+08:00" {
		t.Fatalf("currentRow 不应被旧样本回退: %+v", cur)
	}
	var dur int64
	_ = appDB().QueryRow("SELECT dur FROM live WHERE id=?", cur.ID).Scan(&dur)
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
	_ = appDB().QueryRow("SELECT last_ts, plays, dur FROM music WHERE day=? AND title=?", d, "BOOM").Scan(&last, &plays, &dur)
	eq(t, "last_ts 未回退", last, d+"T10:01:00+08:00")
	eq(t, "plays 未误增", plays, int64(1))
	eq(t, "dur 未变（含首采基础步长 30s）", dur, int64(90))

	// 旧库无 dur 列（自动迁移补列 + dur=0 按单次最多 5 分钟封顶）
	oldPath := filepath.Join(t.TempDir(), "app.db")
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

	dataDir = filepath.Dir(oldPath)
	resetAppDB()
	t.Cleanup(resetAppDB)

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
	c.NetEase.API = srv.URL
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
	_ = appDB().QueryRow("SELECT COUNT(*) FROM music WHERE day=?", d).Scan(&cnt)
	eq(t, "只写入 2 首真正音乐", cnt, 2)
}

func TestAddMusicDurationReplayAndCrossDeviceDedup(t *testing.T) {
	setupDL(t, false)
	d := "2026-12-16"

	// 1. 隔 3 小时各只采到 1 次（原 chaos.exe 假 10 分钟 Bug）：不能误走 dur=0 旧库 5 分钟封顶
	chaos := M{"title": "chaos.exe", "artist": "三Z-STUDIO/HOYO-MiX", "song_id": 3402236035}
	ray := M{"title": "ray", "artist": "花譜", "song_id": 3340114786}
	_ = addMusic(d, d+"T08:11:57+08:00", chaos)
	_ = addMusic(d, d+"T08:14:10+08:00", ray)
	_ = addMusic(d, d+"T11:07:27+08:00", chaos)
	var plays, dur int64
	_ = appDB().QueryRow("SELECT plays, dur FROM music WHERE day=? AND title=?", d, "chaos.exe").Scan(&plays, &dur)
	eq(t, "零散两次采样 plays=2", plays, int64(2))
	eq(t, "零散两次采样 dur=60s", dur, int64(60))
	eq(t, "零散两次采样分钟数为 1 而非 10", musicMinutes(d+"T08:11:57+08:00", d+"T11:07:27+08:00", plays, dur), int64(1))

	// 2. 连续 30s 采样听完一整首 3m34s 歌：不再少算最后一个采样周期
	d2 := "2026-12-14"
	sake := M{"title": "心碎烧酒", "artist": "ChiliChill乐团, 洛天依Official", "song_id": 1430256894}
	for _, ts := range []string{
		d2 + "T06:52:18+08:00", d2 + "T06:52:48+08:00", d2 + "T06:53:19+08:00",
		d2 + "T06:53:49+08:00", d2 + "T06:54:20+08:00", d2 + "T06:54:50+08:00", d2 + "T06:55:21+08:00",
	} {
		_ = addMusic(d2, ts, sake)
	}
	_ = appDB().QueryRow("SELECT plays, dur FROM music WHERE day=? AND title=?", d2, "心碎烧酒").Scan(&plays, &dur)
	eq(t, "连续听完一首 3m34s 歌 dur=213s", dur, int64(213))
	eq(t, "连续听完一首 3m34s 歌计 4 分钟", musicMinutes(d2+"T06:52:18+08:00", d2+"T06:55:21+08:00", plays, dur), int64(4))

	// 3. 切到别的歌 3 分钟后再回来重播（原 120~600s 死区）：应计第 2 次并累加时长
	other := M{"title": "WHITE NIGHT", "artist": "Jake Miller, HOYO-MiX", "song_id": 2123828258}
	for _, ts := range []string{d2 + "T06:55:52+08:00", d2 + "T06:56:23+08:00", d2 + "T06:56:53+08:00", d2 + "T06:57:24+08:00"} {
		_ = addMusic(d2, ts, other)
	}
	// 手机端上报同一首歌（歌手用 / 分隔且标题带副标题，但 song_id 相同）：应合并到同一行
	sakePhone := M{"title": "心碎烧酒 (手机版副标题)", "artist": "ChiliChill乐团/洛天依Official", "song_id": 1430256894}
	for _, ts := range []string{d2 + "T06:59:00+08:00", d2 + "T06:59:30+08:00", d2 + "T07:00:00+08:00"} {
		_ = addMusic(d2, ts, sakePhone)
	}
	var cnt int
	_ = appDB().QueryRow("SELECT COUNT(*) FROM music WHERE day=? AND song_id=?", d2, 1430256894).Scan(&cnt)
	eq(t, "PC 与手机同 song_id 合并为一行", cnt, 1)
	_ = appDB().QueryRow("SELECT plays, dur FROM music WHERE day=? AND song_id=?", d2, 1430256894).Scan(&plays, &dur)
	eq(t, "隔一首歌再播 plays=2", plays, int64(2))
	eq(t, "两遍累计 dur=213+90=303s", dur, int64(303))

	// 4. 同一首歌暂停 3 分钟后继续播（中间未切歌）：不重复计次，但补基础采样步长
	d3 := "2026-12-15"
	localPC := M{"title": "本地同人曲", "artist": "社团A, 歌姬B"}
	localPhone := M{"title": "本地同人曲", "artist": "社团A/歌姬B"}
	for _, ts := range []string{d3 + "T10:00:00+08:00", d3 + "T10:00:30+08:00", d3 + "T10:01:00+08:00"} {
		_ = addMusic(d3, ts, localPC)
	}
	for _, ts := range []string{d3 + "T10:04:00+08:00", d3 + "T10:04:30+08:00", d3 + "T10:05:00+08:00"} {
		_ = addMusic(d3, ts, localPhone)
	}
	_ = appDB().QueryRow("SELECT COUNT(*) FROM music WHERE day=?", d3).Scan(&cnt)
	eq(t, "无 song_id 时按规范化歌名歌手合并", cnt, 1)
	_ = appDB().QueryRow("SELECT plays, dur FROM music WHERE day=?", d3).Scan(&plays, &dur)
	eq(t, "暂停续播不虚增 plays", plays, int64(1))
	eq(t, "暂停续播两段各 90s 共 180s", dur, int64(180))

	// 5. 熄屏 idle 状态上报音乐：按 ts 所在日期入库且不写假活动记录
	_, ierr := ingestLive(M{
		"idle": true,
		"ts":   "2026-12-16T23:10:00+08:00",
		"music": M{
			"playing": true,
			"title":   "缥缈愿",
			"artist":  "MOCKER44./洛天依",
			"source":  "com.netease.cloudmusic",
		},
	}, "phone1", "手机")
	if ierr != nil {
		t.Fatalf("熄屏音乐上报失败: %v", ierr)
	}
	_ = appDB().QueryRow("SELECT COUNT(*) FROM music WHERE day='2026-12-16' AND title='缥缈愿'").Scan(&cnt)
	eq(t, "熄屏音乐按 ts 日期入库", cnt, 1)
	_ = appDB().QueryRow("SELECT COUNT(*) FROM live WHERE host='phone1'").Scan(&cnt)
	eq(t, "熄屏音乐不写假活动", cnt, 0)

	// 6. musicHistory 跨日多端合并（同 song_id 不拆两项，且 "/" 与 "," 歌手合并为同一首歌手）
	histMu.Lock()
	histData = nil
	histMu.Unlock()
	today := todayKey()
	yest := dayOf(time.Now().In(loc).AddDate(0, 0, -1))
	_ = addMusic(yest, yest+"T20:00:00+08:00", M{"title": "跨端曲", "artist": "乐团X, 歌手Y", "song_id": 999888})
	_ = addMusic(today, today+"T09:00:00+08:00", M{"title": "跨端曲 (Phone)", "artist": "乐团X/歌手Y", "song_id": 999888})
	hist := musicHistory()
	if hist == nil {
		t.Fatal("musicHistory 不应为 nil")
	}
	hits := 0
	for _, raw := range asA(asM(hist["top"])["d7"]) {
		item := asM(raw)
		if strings.HasPrefix(toStr(item["title"]), "跨端曲") {
			hits++
			eq(t, "跨日同 song_id 合并播放次数", toNum(item["plays"]), 2.0)
		}
	}
	eq(t, "跨日同 song_id 在周榜只占 1 项", hits, 1)
	artistHits := 0
	for _, raw := range asA(hist["artists"]) {
		a := asM(raw)
		if toStr(a["name"]) == "乐团X" {
			artistHits++
			eq(t, "歌手榜按 / 和 , 统一拆分合并", toNum(a["plays"]), 2.0)
		}
	}
	eq(t, "歌手榜命中 乐团X", artistHits, 1)
}
