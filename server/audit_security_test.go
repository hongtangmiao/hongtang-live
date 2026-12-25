package main

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNEUpstreamErrorNeverLeaksCookieOrInternalURL(t *testing.T) {
	origDir := dataDir
	origCfg := conf()
	origOwner := owner
	defer func() {
		dataDir = origDir
		setConfig(origCfg)
		ownerMu.Lock()
		owner = origOwner
		ownerMu.Unlock()
		nsMu.Lock()
		nsEntries = map[string]*nsEntry{}
		nsMu.Unlock()
	}()

	dataDir = t.TempDir()
	// 启动后立即关闭，触发真实 TCP connection refused，产生含完整 URL（含 cookie 查询串）的 *url.Error
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()

	c := cloneConfig(origCfg)
	c.NetEase.API = deadURL
	c.NetEase.BindKey = "test-bind-key"
	setConfig(c)

	secretCookie := "MUSIC_U=super_secret_cookie_xyz987"
	setOwner(secretCookie, M{"userId": 1001, "nickname": "Owner"})

	// 1. 访客命中 nsKnown 的缓存缺失路径（502）绝不能回显 cookie 或内网地址
	req := httptest.NewRequest("GET", "http://example.com/api/ne/user/playlist?uid=1001&limit=20", nil)
	rec := httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 502 {
		t.Fatalf("expected 502 on dead upstream, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, leak := range []string{"super_secret_cookie_xyz987", "MUSIC_U", "127.0.0.1", deadURL} {
		if strings.Contains(body, leak) {
			t.Fatalf("502 response leaked %q: %s", leak, body)
		}
	}

	// 2. POST 登录上游失败（504）同样不能泄露内网地址
	req2 := httptest.NewRequest("POST", "http://example.com/api/ne/login/cellphone?bind_key=test-bind-key", strings.NewReader("phone=13800138000&password=abc"))
	rec2 := httptest.NewRecorder()
	route(rec2, req2)
	if rec2.Code != 504 {
		t.Fatalf("expected 504 on dead POST upstream, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if strings.Contains(rec2.Body.String(), "127.0.0.1") {
		t.Fatalf("504 response leaked internal upstream address: %s", rec2.Body.String())
	}
}

func TestNEUnboundRequiresAdminAndLogoutCannotWipeOwner(t *testing.T) {
	origDir := dataDir
	origCfg := conf()
	origOwner := owner
	defer func() {
		dataDir = origDir
		setConfig(origCfg)
		ownerMu.Lock()
		owner = origOwner
		ownerMu.Unlock()
	}()

	dataDir = t.TempDir()
	mockUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/qr/key":
			_, _ = w.Write([]byte(`{"code":200,"data":{"unikey":"k1"}}`))
		case "/login/qr/create":
			_, _ = w.Write([]byte(`{"code":200,"data":{"qrimg":"img","qrurl":"url"}}`))
		case "/login/cellphone":
			_, _ = w.Write([]byte(`{"code":200,"cookie":"MUSIC_U=hijack_cookie"}`))
		case "/user/account":
			_, _ = w.Write([]byte(`{"code":200,"profile":{"userId":9,"nickname":"Attacker"}}`))
		case "/logout":
			_, _ = w.Write([]byte(`{"code":200}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer mockUp.Close()

	c := cloneConfig(origCfg)
	c.NetEase.API = mockUp.URL
	c.NetEase.BindKey = ""
	c.Admin.PasswordHash = "pbkdf2_sha256$200000$salt$00"
	c.Admin.Secret = "test-admin-secret-for-ne"
	setConfig(c)

	// 1. 尚未绑定 owner 时，匿名访客不能拉二维码或登录抢注 owner
	ownerMu.Lock()
	owner = nil
	ownerMu.Unlock()

	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/ne/qr", ""},
		{"POST", "/api/ne/login/cellphone", "phone=13800138000&password=123"},
	} {
		req := httptest.NewRequest(tc.method, "http://example.com"+tc.path, strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		route(rec, req)
		if rec.Code != 403 {
			t.Fatalf("unbound anonymous %s %s = %d, want 403: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	if ownerExists() {
		t.Fatal("anonymous request hijacked unbound owner")
	}

	// 2. 已有 owner 时，非管理员会话调用 POST /api/ne/logout 绝不能清掉站点 owner
	setOwner("MUSIC_U=real_owner_cookie", M{"userId": 1, "nickname": "RealOwner"})
	sid := "nonadmin_sid_001"
	sessMu.Lock()
	sessions[sid] = &neSession{cookie: "MUSIC_U=visitor_cookie", profile: M{"userId": 2}, ts: time.Now()}
	sessMu.Unlock()
	defer func() {
		sessMu.Lock()
		delete(sessions, sid)
		sessMu.Unlock()
	}()

	req := httptest.NewRequest("POST", "http://example.com/api/ne/logout", nil)
	req.AddCookie(&http.Cookie{Name: "ne_sid", Value: sid})
	rec := httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 200 {
		t.Fatalf("visitor logout = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !ownerExists() {
		t.Fatal("non-admin logout wiped global owner.json")
	}

	// 3. 管理员带有效 admin cookie 调用 logout 可以正常解绑 owner
	sessMu.Lock()
	sessions[sid] = &neSession{cookie: "MUSIC_U=real_owner_cookie", profile: M{"userId": 1}, ts: time.Now()}
	sessMu.Unlock()
	reqAdmin := httptest.NewRequest("POST", "http://example.com/api/ne/logout", nil)
	reqAdmin.AddCookie(&http.Cookie{Name: "ne_sid", Value: sid})
	exp := time.Now().Add(time.Hour).Unix()
	reqAdmin.AddCookie(&http.Cookie{Name: adminCookie, Value: itoa(exp) + "." + itoa(int64(c.Admin.Epoch)) + "." + adminSig(exp, c.Admin.Epoch)})
	recAdmin := httptest.NewRecorder()
	route(recAdmin, reqAdmin)
	if recAdmin.Code != 200 {
		t.Fatalf("admin logout = %d, want 200: %s", recAdmin.Code, recAdmin.Body.String())
	}
	if ownerExists() {
		t.Fatal("admin logout should clear owner")
	}
}

func TestDailyReportEnforcesPrivacySecretAndHideTitleApps(t *testing.T) {
	setupDL(t, false)
	cfg := dlCfg()
	export := M{
		"date": "2026-10-28",
		"buckets": M{
			"window": []any{
				M{"timestamp": "2026-10-28T09:00:00+08:00", "duration": 600.0, "data": M{"app": "1Password.exe", "title": "Bank Master Password", "url": "https://vault.example.com/secret"}},
				M{"timestamp": "2026-10-28T09:10:00+08:00", "duration": 600.0, "data": M{"app": "WeChat.exe", "title": "Secret Chat With Alice"}},
				M{"timestamp": "2026-10-28T09:20:00+08:00", "duration": 600.0, "data": M{"app": "Code.exe", "title": "main.go - hongtang-live"}},
			},
			"afk": []any{
				M{"timestamp": "2026-10-28T09:00:00+08:00", "duration": 1800.0, "data": M{"status": "not-afk"}},
			},
		},
	}

	day := buildDay(export, cfg, nil)
	ctx := buildContext(day, cfg)
	md := toMarkdown(day, NewOM())

	dayJSON, _ := json.Marshal(day)
	ctxJSON, _ := json.Marshal(ctx)
	allOut := string(dayJSON) + "\n" + string(ctxJSON) + "\n" + md

	for _, forbidden := range []string{"1Password", "Bank Master Password", "vault.example.com", "Secret Chat With Alice"} {
		if strings.Contains(allOut, forbidden) {
			t.Fatalf("daily report pipeline leaked private string %q", forbidden)
		}
	}
	if !strings.Contains(allOut, "Code.exe") || !strings.Contains(allOut, "main.go") {
		t.Fatalf("normal app/title should remain in daily report output")
	}
}

func TestRealtimePrivacyStripsBasicAuthAndEnforcesBrowserHideTitle(t *testing.T) {
	if got := domainOf("https://admin:hunter2@www.nas.local:8080/panel"); got != "nas.local:8080" {
		t.Fatalf("domainOf leaked credentials: %q", got)
	}
	if got := pyDomain("https://admin:hunter2@www.nas.local:8080/panel"); got != "nas.local:8080" {
		t.Fatalf("pyDomain leaked credentials: %q", got)
	}
	if k, name := liveKey("https://u:p@www.huya.com/123"); k != "live:huya.com" || name != "虎牙" {
		t.Fatalf("liveKey leaked credentials: %q %q", k, name)
	}
	if got := sanitizePublicURL("https://u:p@live.bilibili.com/123?token=secret#frag"); got != "https://live.bilibili.com/123" {
		t.Fatalf("sanitizePublicURL = %q", got)
	}

	setupDL(t, true)
	cfg := dlCfg()

	// 浏览器访问 Telegram Web：虽然 public_show_title=true，但标题命中 hide_title_apps 不能暴露
	d := describe(cfg, "chrome.exe", "Telegram - Private DM with Bob", "https://web.telegram.org/k/")
	if strings.Contains(d.Label, "Private DM") || strings.Contains(d.Title, "Private DM") {
		t.Fatalf("browser title bypassed hide_title_apps: label=%q title=%q", d.Label, d.Title)
	}

	// 私密 URL 命中 secret_apps 时，sample.URL 必须清空
	s := buildSample(cfg, M{"app": "chrome.exe", "title": "Login", "url": "https://my.1password.com/vault/1"})
	if s.Cat != "私密" || s.URL != "" {
		t.Fatalf("secret URL not scrubbed: cat=%q url=%q", s.Cat, s.URL)
	}
}

func TestClientIPPrefersXRealIPAndLimiterDoesNotWipeOnOverflow(t *testing.T) {
	req := httptest.NewRequest("POST", "http://example.com/api/admin/login", nil)
	req.RemoteAddr = "172.17.0.1:43210"
	req.Header.Set("X-Real-IP", "203.0.113.5")
	req.Header.Set("CF-Connecting-IP", "198.51.100.9")
	req.Header.Set("Cf-Ray", "abc-LAX")
	if got := clientIP(req); got != "203.0.113.5" {
		t.Fatalf("clientIP should prefer X-Real-IP over CF-Connecting-IP, got %q", got)
	}

	// 无 X-Real-IP 且无 Cf-Ray 时，伪造 CF-Connecting-IP 必须被忽略
	req2 := httptest.NewRequest("POST", "http://example.com/api/admin/login", nil)
	req2.RemoteAddr = "172.17.0.1:43210"
	req2.Header.Set("CF-Connecting-IP", "198.51.100.9")
	if got := clientIP(req2); got != "172.17.0.1" {
		t.Fatalf("spoofed CF-Connecting-IP without Cf-Ray accepted: %q", got)
	}

	// 有 Cf-Ray（Cloudflare Tunnel）且无 X-Real-IP 时正常生效
	req2.Header.Set("Cf-Ray", "999-SJC")
	if got := clientIP(req2); got != "198.51.100.9" {
		t.Fatalf("valid Cloudflare Tunnel CF-Connecting-IP rejected: %q", got)
	}

	// limiter 超过 5000 个 key 时不能整表清空，已被封禁的活跃 IP 仍应保持封禁
	var lim limiter
	for i := 0; i < 10; i++ {
		lim.hit("attacker", 10, time.Minute)
	}
	if !lim.blocked("attacker", 10, time.Minute) {
		t.Fatal("attacker should be blocked before flood")
	}
	for i := 0; i < 5010; i++ {
		lim.hit("fake-"+itoa(int64(i)), 10, time.Minute)
	}
	if !lim.blocked("attacker", 10, time.Minute) {
		t.Fatal("limiter wiped active block on >5000 key flood")
	}
}

func TestPeekConnPreservesReadDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	pc := &peekConn{Conn: server, br: bufio.NewReaderSize(server, 4096)}
	if err := pc.SetReadDeadline(time.Now().Add(120 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	// 发送 1 字节不发换行，模拟 Slowloris
	go func() {
		_, _ = client.Write([]byte("G"))
	}()

	buf := make([]byte, 16)
	n, err := pc.Read(buf)
	if err != nil || n != 1 || buf[0] != 'G' {
		t.Fatalf("first read = (%d, %v), want (1, nil)", n, err)
	}
	// 后续读取必须继承原 ReadDeadline 而超时，而不是无限阻塞
	done := make(chan error, 1)
	go func() {
		_, rerr := pc.Read(buf)
		done <- rerr
	}()
	select {
	case rerr := <-done:
		ne, ok := rerr.(net.Error)
		if !ok || !ne.Timeout() {
			t.Fatalf("expected timeout error after partial header, got %v", rerr)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("peekConn cleared ReadDeadline and hung indefinitely (Slowloris)")
	}
}
