package main

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

/* 音乐：歌名 + 歌手 → 封面和网易云链接（按歌缓存一小时） */

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

var (
	musicCacheMu sync.Mutex
	musicCache   = map[string]struct {
		at       time.Time
		v        M
		artistOK bool
	}{}
	reBracket = regexp.MustCompile(`[（(\[【].*?[)）\]】]`)
)

// pyQuote：urllib.parse.quote（safe="/"）
func pyQuote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || strings.IndexByte("_.-~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)>>4, 16)+strconv.FormatInt(int64(c)&15, 16)))
		}
	}
	return b.String()
}

// normSongName：只留字母和数字，用来比歌名（大小写、空格、标点、全半角的差异都抹掉）
func normSongName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bigramDice：二元组 Dice 系数（按 rune 切，中文也能用）
func bigramDice(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 2 || len(rb) < 2 {
		if a == b {
			return 1
		}
		return 0
	}
	cnt := map[string]int{}
	for i := 0; i+1 < len(ra); i++ {
		cnt[string(ra[i:i+2])]++
	}
	hit := 0
	for i := 0; i+1 < len(rb); i++ {
		g := string(rb[i : i+2])
		if cnt[g] > 0 {
			cnt[g]--
			hit++
		}
	}
	return 2 * float64(hit) / float64(len(ra)-1+len(rb)-1)
}

// sameSongName：网易云搜出来的这首歌，和上报的标题到底是不是同一首。
// 搜索接口 limit=1 只返回「最像的」，标题是视频标题时也能搜到一首无关的歌
// （实测：X 视频标题「…咳嗽一声就能瞬间明白对方需求。」搜到了歌名「瞬间」的歌），
// 不校验的话就会给它套上别人的封面、专辑和 song_id。
func sameSongName(name, title string) bool {
	n, t := normSongName(name), normSongName(title)
	if n == "" || t == "" {
		return false
	}
	if n == t {
		return true
	}
	short, long := n, t
	if len([]rune(short)) > len([]rune(long)) {
		short, long = long, short
	}
	ls, ll := len([]rune(short)), len([]rune(long))
	// 名副其实的包含：长出来的部分只能是 (Live)、(feat. xxx) 这类尾巴。
	// 长标题里凑巧出现一个短歌名不算，否则「…瞬间…」就会匹配到歌名「瞬间」。
	if strings.Contains(long, short) {
		extra := ll - ls
		if extra <= 4 || float64(extra) <= 0.5*float64(ll) {
			return true
		}
		return false
	}
	return bigramDice(n, t) >= 0.5
}

// 浏览器上报的来源：统一走主配置 privacy.browser_apps，兼容安卓包名（com.android.chrome）、
// Windows SMTC AUMID（Microsoft.MicrosoftEdge_...）和 Linux 进程名（google-chrome）
func looksLikeBrowser(source string) bool {
	s := strings.TrimSpace(source)
	if s == "" {
		return false
	}
	cfg := dlCfg()
	if cfg == nil {
		cfg = dlDefaults()
	}
	if isBrowser(cfg, s) {
		return true
	}
	low := strings.ToLower(s)
	for _, p := range dList(cfg, "privacy", "browser_apps") {
		lp := strings.ToLower(strings.TrimSpace(p))
		if lp == "" {
			continue
		}
		if len(lp) <= 3 {
			if reSearch(pyRe(`(?:^|[^a-z])`+regexp.QuoteMeta(lp)+`(?:[^a-z]|$)`, true), low) {
				return true
			}
			continue
		}
		if strings.Contains(low, lp) {
			return true
		}
	}
	return false
}

// 已知音乐播放器（PC + Android，与 agent/agent.go、android Media.java 对齐）；
// 来自这些应用的播放记录即使网易云搜不到（本地/同人曲）也照收
var knownMusicSources = []string{
	"cloudmusic", "netease", "qqmusic", "kugou", "kuwo", "spotify", "foobar", "music.ui",
	"aimp", "groove", "cider", "rhythmbox", "elisa", "amberol", "lollypop", "clementine",
	"strawberry", "audacious", "deadbeef", "yesplaymusic", "feishin", "mpd", "folia", "mygo",
	"apple.android.music", "applemusic", "poweramp", "musicolet", "salt", "symfonium",
	"plexamp", "finamp", "navidrome", "tidal", "deezer", "qobuz", "migu", "xiami",
	"mediacenter", "com.huawei.music", "android.music", "samsung.android.app.music",
	"oppo.music", "vivo.music", "miui.player", "musicplayer", "lx-music", "lxmusic",
	"listen1", "musicbee", "simpmusic", "ytmusic", "youtube.music",
}

// 明确的视频 / 社交 App 来源（非音乐播放器）：一律不记作听歌
var videoMusicSources = []string{
	"twitter", "com.twitter.android", "tv.danmaku.bili", "bilibili", "com.ss.android.ugc",
	"zhiliaoapp", "musically", "youtube", "qqlive", "youku", "iqiyi", "mgtv", "kuaishou",
	"netflix", "douyu", "huya", "twitch", "tencent.mm", "mobileqq", "weibo", "com.xingin.xhs",
	"xiaohongshu", "instagram", "reddit", "zhihu", "tieba", "telegram", "unigram", "discord",
	"tiktok", "douyin", "potplayer", "mpv", "jellyfin", "emby", "video", "player",
}

// 网页 / 媒体元数据里出现这些站点痕迹就视为视频或社交动态
var videoTextHints = []string{
	"x.com", "twitter.com", "twitter", "pornhub", "xvideos", "xnxx", "missav", "hanime",
	"nhentai", "spankbang", "eporner", "javbus", "bilibili", "b23.tv", "douyin", "tiktok",
	"youtube", "youtu.be", "netflix", "iqiyi", "youku", "v.qq.com", "mgtv", "acfun",
	"nicovideo", "twitch", "dailymotion", "weibo", "xiaohongshu", "fanbox", "fantia", "ci-en",
}

func knownMusicSource(source string) bool {
	low := strings.ToLower(strings.TrimSpace(source))
	if low == "" {
		return false
	}
	for _, k := range knownMusicSources {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

func looksLikeVideoSource(source string) bool {
	low := strings.ToLower(strings.TrimSpace(source))
	if low == "" || knownMusicSource(low) {
		return false
	}
	for _, k := range videoMusicSources {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

func looksLikeVideoText(s string) bool {
	low := strings.ToLower(s)
	if low == "" {
		return false
	}
	for _, k := range videoTextHints {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

func looksLikeVideoPageTitle(title string) bool {
	low := strings.ToLower(strings.TrimSpace(title))
	if low == "" {
		return false
	}
	if looksLikeVideoText(low) {
		return true
	}
	return strings.HasSuffix(low, " / x") || strings.Contains(low, " / x - ") ||
		strings.HasSuffix(low, " / twitter") || strings.Contains(low, " / twitter - ")
}

func songArtistNames(s0 M) []string {
	var out []string
	for _, key := range []string{"ar", "artists"} {
		for _, raw := range asA(s0[key]) {
			am := asM(raw)
			if am == nil {
				continue
			}
			if name := pyStrip(toStr(am["name"])); name != "" {
				out = append(out, name)
			}
			for _, ak := range []string{"alias", "tns"} {
				for _, a := range asA(am[ak]) {
					if s := pyStrip(toStr(a)); s != "" {
						out = append(out, s)
					}
				}
			}
		}
	}
	return out
}

func sameArtist(songArtists []string, reported string) bool {
	rep := normSongName(reported)
	if rep == "" || len(songArtists) == 0 {
		return false
	}
	repLen := len([]rune(rep))
	for _, ar := range songArtists {
		na := normSongName(ar)
		if na == "" {
			continue
		}
		if na == rep {
			return true
		}
		// 子串包含要求较短方至少 2 个字符，避免 "@a" 这类单字符账号名误命中所有含 "a" 的歌手
		shortLen := len([]rune(na))
		if repLen < shortLen {
			shortLen = repLen
		}
		if shortLen >= 2 && (strings.Contains(rep, na) || strings.Contains(na, rep)) {
			return true
		}
		if bigramDice(na, rep) >= 0.5 {
			return true
		}
	}
	return false
}

func musicAPIBase() string {
	return strings.TrimRight(or(dStr(dlCfg(), "music", "api_base"), conf().NetEase.API), "/")
}

func httpsURL(u string) string {
	if strings.HasPrefix(u, "http://") {
		return "https://" + u[7:]
	}
	return u
}

func enrichMusic(m M) M {
	out, _ := enrichMusicMatch(m)
	return out
}

func enrichMusicMatch(m M) (M, bool) {
	title, artist, album := pyStrip(toStr(m["title"])), pyStrip(toStr(m["artist"])), pyStrip(toStr(m["album"]))
	if title == "" {
		return M{}, false
	}
	key := title + "|" + artist
	musicCacheMu.Lock()
	if hit, ok := musicCache[key]; ok {
		ttl := time.Hour
		if !truthy(hit.v["cover"]) {
			ttl = 2 * time.Minute // 没拿到封面时短缓存，避免偶发失败一直无封面
		}
		if time.Since(hit.at) < ttl {
			musicCacheMu.Unlock()
			return hit.v, hit.artistOK
		}
	}
	musicCacheMu.Unlock()
	out := M{"title": title, "artist": artist, "album": album, "cover": "", "url": "", "song_id": 0}
	var fallback M
	artistOK := false
	base := musicAPIBase()
	if base != "" {
		cleaned := pyStrip(reBracket.ReplaceAllString(title, ""))
		seen := map[string]bool{}
		hdr := map[string]string{"User-Agent": browserUA}
		ckParam := ""
		if ck, _ := getOwner(); ck != "" {
			ckParam = "&cookie=" + formEscape(ck)
		}
		applySong := func(dst M, s0 M, fallbackPic string) {
			sid := s0["id"]
			al := asM(s0["al"])
			pic := or(toStr(al["picUrl"]), fallbackPic)
			dst["cover"] = httpsURL(pic)
			dst["album"] = or(toStr(al["name"]), album)
			dst["song_id"] = sid
			dst["url"] = "https://music.163.com/song?id=" + toStr(sid)
		}
		for _, q := range []string{pyStrip(title + " " + artist), pyStrip(title), pyStrip(cleaned + " " + artist)} {
			if q == "" || seen[q] {
				continue
			}
			seen[q] = true
			// 优先 /cloudsearch（直接带 al.picUrl，一次请求拿全）
			if cs, err := fetchJSONOnce(base+"/cloudsearch?keywords="+pyQuote(q)+"&type=1&limit=5"+ckParam, hdr, 8*time.Second); err == nil {
				matched := false
				for _, raw := range asA(asM(cs["result"])["songs"]) {
					s0 := asM(raw)
					if s0 == nil || !sameSongName(toStr(s0["name"]), title) {
						continue
					}
					if artist != "" && sameArtist(songArtistNames(s0), artist) {
						applySong(out, s0, "")
						artistOK, matched = true, true
						break
					}
					if fallback == nil {
						fallback = M{"title": title, "artist": artist, "album": album, "cover": "", "url": "", "song_id": 0}
						applySong(fallback, s0, "")
					}
				}
				if matched {
					break
				}
				if artist == "" && fallback != nil {
					out = fallback
					break
				}
			}
			// 兜底：/search + /song/detail
			found, err := fetchJSONOnce(base+"/search?keywords="+pyQuote(q)+"&type=1&limit=5"+ckParam, hdr, 8*time.Second)
			if err != nil {
				continue
			}
			songs := asA(asM(found["result"])["songs"])
			if len(songs) == 0 {
				continue
			}
			var ids []string
			songByID := map[string]M{}
			for _, raw := range songs {
				sm := asM(raw)
				if sm == nil {
					continue
				}
				sid := toStr(sm["id"])
				if sid == "" {
					continue
				}
				ids = append(ids, sid)
				songByID[sid] = sm
			}
			if len(ids) == 0 {
				continue
			}
			detail, err := fetchJSONOnce(base+"/song/detail?ids="+strings.Join(ids, ",")+ckParam, hdr, 8*time.Second)
			if err != nil {
				continue
			}
			matched := false
			for _, raw := range asA(detail["songs"]) {
				s0 := asM(raw)
				if s0 == nil || !sameSongName(toStr(s0["name"]), title) {
					continue
				}
				fbPic := toStr(asM(songByID[toStr(s0["id"])]["album"])["picUrl"])
				if artist != "" && sameArtist(songArtistNames(s0), artist) {
					applySong(out, s0, fbPic)
					artistOK, matched = true, true
					break
				}
				if fallback == nil {
					fallback = M{"title": title, "artist": artist, "album": album, "cover": "", "url": "", "song_id": 0}
					applySong(fallback, s0, fbPic)
				}
			}
			if matched {
				break
			}
			if artist == "" && fallback != nil {
				out = fallback
				break
			}
		}
	}
	if !truthy(out["song_id"]) && fallback != nil {
		out = fallback
	}
	if !truthy(out["url"]) {
		out["url"] = "https://music.163.com/#/search/m/?s=" + pyQuote(pyStrip(title+" "+artist))
	}
	musicCacheMu.Lock()
	if len(musicCache) > 500 {
		musicCache = map[string]struct {
			at       time.Time
			v        M
			artistOK bool
		}{}
	}
	musicCache[key] = struct {
		at       time.Time
		v        M
		artistOK bool
	}{time.Now(), out, artistOK}
	musicCacheMu.Unlock()
	return out, artistOK
}

// applyMusic：返回要写进 devices.music 的值；nil 表示不动（SMTC 读不到时保留上一次）
func applyMusic(p M, day, ts string) *string {
	if !dTruthy(dlCfg(), "music", "enabled") {
		return nil
	}
	m, ok := p["music"].(map[string]any)
	if !ok {
		return nil
	}
	if truthy(m["playing"]) && truthy(m["title"]) {
		source := toStr(m["source"])
		title, artist, album := pyStrip(toStr(m["title"])), pyStrip(toStr(m["artist"])), pyStrip(toStr(m["album"]))
		knownMusic := knownMusicSource(source)
		isBrowserSrc := looksLikeBrowser(source)
		if !knownMusic {
			if looksLikeVideoSource(source) || looksLikeVideoText(title+"\n"+artist+"\n"+album) || isNoiseMusic(title, artist) {
				empty := ""
				return &empty
			}
			if isBrowserSrc {
				if looksLikeVideoText(toStr(p["url"])) {
					empty := ""
					return &empty
				}
				if looksLikeBrowser(toStr(p["app"])) && looksLikeVideoPageTitle(toStr(p["title"])) {
					empty := ""
					return &empty
				}
			}
		}
		e, artistOK := enrichMusicMatch(m)
		// 浏览器或未知非音乐软件：必须在网易云匹配到歌曲，且歌手也对得上（避免 X 短推文撞歌名被当音乐）。
		if !knownMusic {
			if isBrowserSrc {
				if !truthy(e["song_id"]) || !artistOK {
					empty := ""
					return &empty
				}
			} else if strings.TrimSpace(source) != "" && musicAPIBase() != "" {
				if !truthy(e["song_id"]) || (artist != "" && !artistOK) {
					empty := ""
					return &empty
				}
			}
		}
		logErr("add_music", addMusic(day, ts, e))
		s := string(jsonBytes(e))
		return &s
	}
	reason := ""
	if truthy(m["reason"]) {
		reason = toStr(m["reason"])
	}
	if reason == "unknown" || reason == "none" {
		return nil
	}
	if _, has := m["playing"]; has || reason == "paused" || reason == "video" {
		empty := ""
		return &empty
	}
	return nil
}
