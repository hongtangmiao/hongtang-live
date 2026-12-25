package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCrossOriginAndCORS(t *testing.T) {
	cases := []struct {
		origin string
		host   string
		want   bool
	}{
		{"", "example.com", false},
		{"https://example.com", "example.com", false},
		{"http://example.com", "EXAMPLE.COM", false},
		{"null", "example.com", true},
		{"  null  ", "example.com", true},
		{"file:///etc/passwd", "example.com", true},
		{"javascript:alert(1)", "example.com", true},
		{"https://evil.example", "example.com", true},
		{"http://example.com.evil.com", "example.com", true},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "http://"+tc.host+"/api/site", nil)
		r.Host = tc.host
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if got := crossOrigin(r); got != tc.want {
			t.Errorf("crossOrigin(origin=%q, host=%q) = %v, want %v", tc.origin, tc.host, got, tc.want)
		}
	}

	// OPTIONS with Origin: null must be 403 and never reflect ACAO: null
	req := httptest.NewRequest("OPTIONS", "http://example.com/api/ne/user/account", nil)
	req.Host = "example.com"
	req.Header.Set("Origin", "null")
	rec := httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 403 {
		t.Fatalf("OPTIONS Origin: null status = %d, want 403", rec.Code)
	}
	if acao := rec.Header().Get("Access-Control-Allow-Origin"); acao != "" {
		t.Fatalf("OPTIONS Origin: null reflected ACAO = %q", acao)
	}

	// Same-origin OPTIONS succeeds and echoes verified origin
	req2 := httptest.NewRequest("OPTIONS", "http://example.com/api/ne/user/account", nil)
	req2.Host = "example.com"
	req2.Header.Set("Origin", "https://example.com")
	rec2 := httptest.NewRecorder()
	route(rec2, req2)
	if rec2.Code != 204 {
		t.Fatalf("same-origin OPTIONS status = %d, want 204", rec2.Code)
	}
	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "https://example.com" {
		t.Fatalf("same-origin OPTIONS ACAO = %q", got)
	}
}

func TestNEMethodRestrictionsQRGateAndLoginRetry(t *testing.T) {
	origDir := dataDir
	origCfg := conf()
	origOwner := owner
	defer func() {
		dataDir = origDir
		cfgMu.Lock()
		cfgv = origCfg
		cfgMu.Unlock()
		ownerMu.Lock()
		owner = origOwner
		ownerMu.Unlock()
	}()

	dataDir = t.TempDir()
	var accCalls atomic.Int32
	mockUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/qr/key":
			_, _ = w.Write([]byte(`{"code":200,"data":{"unikey":"uk123"}}`))
		case "/login/qr/create":
			_, _ = w.Write([]byte(`{"code":200,"data":{"qrimg":"data:image/png;base64,AA==","qrurl":"https://music.163.com/login"}}`))
		case "/login/cellphone":
			_, _ = w.Write([]byte(`{"code":200,"cookie":"MUSIC_U=valid_cookie_123"}`))
		case "/user/account":
			n := accCalls.Add(1)
			if n == 1 {
				// First fetch fails to return profile, simulating upstream flake
				_, _ = w.Write([]byte(`{"code":200,"profile":null}`))
			} else {
				_, _ = w.Write([]byte(`{"code":200,"profile":{"userId":42,"nickname":"TestUser"}}`))
			}
		default:
			t.Errorf("unexpected upstream call: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer mockUp.Close()

	c := cloneConfig(origCfg)
	c.NetEase.API = mockUp.URL
	c.NetEase.BindKey = "secret-bind-key"
	cfgMu.Lock()
	cfgv = c
	cfgMu.Unlock()

	setOwner("OWNER_COOKIE_SECRET", M{"userId": 1001, "nickname": "Owner"})

	// 1. POST to read-only / cacheable / ownerShared endpoints MUST return 405
	for _, path := range []string{"/api/ne/user/playlist", "/api/ne/record/recent/song", "/api/ne/search", "/api/ne/likelist"} {
		req := httptest.NewRequest("POST", "http://example.com"+path, strings.NewReader("uid=999999"))
		rec := httptest.NewRecorder()
		route(rec, req)
		if rec.Code != 405 {
			t.Fatalf("POST %s = %d, want 405", path, rec.Code)
		}
	}

	// 2. GET /api/ne/logout MUST return 405
	req := httptest.NewRequest("GET", "http://example.com/api/ne/logout", nil)
	rec := httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 405 {
		t.Fatalf("GET /api/ne/logout = %d, want 405", rec.Code)
	}

	// 3. GET /api/ne/qr when owner exists without bind_key MUST return 403
	req = httptest.NewRequest("GET", "http://example.com/api/ne/qr", nil)
	rec = httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 403 {
		t.Fatalf("GET /api/ne/qr without bind_key = %d, want 403", rec.Code)
	}

	// 4. GET /api/ne/qr with valid bind_key over HTTPS succeeds and sets Secure on ne_sid
	req = httptest.NewRequest("GET", "http://example.com/api/ne/qr?bind_key=secret-bind-key", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec = httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 200 {
		t.Fatalf("GET /api/ne/qr with bind_key = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	foundSecure := false
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "ne_sid" && ck.Secure && ck.HttpOnly {
			foundSecure = true
		}
	}
	if !foundSecure {
		t.Fatalf("ne_sid cookie missing Secure/HttpOnly on HTTPS request: %v", rec.Header().Values("Set-Cookie"))
	}

	// 5. POST /api/ne/login/cellphone fallback retry must restore valid cookie (HL-BUG-2)
	req = httptest.NewRequest("POST", "http://example.com/api/ne/login/cellphone?bind_key=secret-bind-key", strings.NewReader("phone=13800138000&password=test"))
	rec = httptest.NewRecorder()
	route(rec, req)
	if rec.Code != 200 {
		t.Fatalf("POST login/cellphone = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	gotCk, gotProf := getOwner()
	if gotCk != "MUSIC_U=valid_cookie_123" || gotProf == nil {
		t.Fatalf("owner cookie wiped after fallback retry: cookie=%q profile=%v", gotCk, gotProf)
	}
}

func TestStatsNetworkSanitization(t *testing.T) {
	origDir := dataDir
	defer func() { dataDir = origDir }()
	dataDir = t.TempDir()

	// Seed an existing legacy pc-snap.json containing sensitive network fields
	legacy := M{
		"at": time.Now().UnixMilli(),
		"snapshot": M{
			"host": "HOME-PC",
			"network": M{
				"timestamp":  time.Now().UnixMilli(),
				"hostname":   "HOME-PC",
				"gateway":    "192.168.1.1",
				"gatewayDev": "Ethernet",
				"dns":        []any{"192.168.1.1", "223.5.5.5"},
				"publicIpv4": "1.2.3.4",
				"publicIpv6": "2409:8a00::1",
				"adapters": []any{
					M{
						"name":            "Ethernet",
						"ipv4":            "192.168.1.102",
						"ipv6":            "2409:8a00:1234::5678",
						"mac":             "48-F3-17-14-2B-97",
						"gateway":         "192.168.1.1",
						"dns":             []any{"192.168.1.1"},
						"bytesReceived":   12345,
						"bytesSent":       6789,
						"recvBytesPerSec": 100,
						"sentBytesPerSec": 50,
					},
				},
			},
		},
	}
	if err := os.WriteFile(filepath.Join(dataDir, "pc-snap.json"), jsonBytes(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	initPC()

	// Check serve path on existing snapshot AND after fresh pcReportTo ingest
	checkClean := func(label string) {
		req := httptest.NewRequest("GET", "http://example.com/api/stats/network?host=pc", nil)
		rec := httptest.NewRecorder()
		route(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s status = %d", label, rec.Code)
		}
		body := rec.Body.String()
		for _, forbidden := range []string{"ipv4", "ipv6", "mac", "gateway", "dns", "192.168.1.102", "2409:8a00", "48-F3-17", "223.5.5.5"} {
			if strings.Contains(strings.ToLower(body), strings.ToLower(forbidden)) {
				t.Fatalf("%s leaked %q in /api/stats/network: %s", label, forbidden, body)
			}
		}
		if !strings.Contains(body, "Ethernet") || !strings.Contains(body, "bytesReceived") {
			t.Fatalf("%s stripped legitimate adapter stats: %s", label, body)
		}
	}

	checkClean("initPC legacy snap")
	pcReportTo("pc", legacy["snapshot"].(M))
	checkClean("pcReportTo ingest")
}

func TestDLSettingsScrubsHealthToken(t *testing.T) {
	origCfg := conf()
	defer func() {
		cfgMu.Lock()
		cfgv = origCfg
		cfgMu.Unlock()
	}()
	c := cloneConfig(origCfg)
	normalizeActivityConfig(c)
	setPath(c.Health, []string{"token"}, "super-secret-health-token")
	setPath(c.Live, []string{"token"}, "super-secret-live-token")
	setPath(c.Analysis, []string{"api_key"}, "super-secret-deepseek-key")
	cfgMu.Lock()
	cfgv = c
	cfgMu.Unlock()

	view := redactedConfig()
	raw, _ := json.Marshal(view)
	s := string(raw)
	if strings.Contains(s, "super-secret-health-token") || strings.Contains(s, "super-secret-live-token") || strings.Contains(s, "super-secret-deepseek-key") {
		t.Fatalf("redactedConfig leaked token: %s", s)
	}
}

func TestTelegramEscapesCategoryAndSongTitle(t *testing.T) {
	day := NewOM(
		"date", "2026-12-06",
		"totals", NewOM("active_sec", 3600.0, "longest_focus_sec", 1800.0, "switches", int64(5)),
		"categories", []any{NewOM("name", "Code <Go> & Rust", "sec", 3600.0)},
		"listened", []any{NewOM("title", "<Song & Dance>")},
	)
	analysis := NewOM("headline", "Good <day> & night")
	msg := tgDailyMessage(M{}, day, analysis)
	if strings.Contains(msg, "<Go>") || strings.Contains(msg, "<Song") {
		t.Fatalf("tgDailyMessage failed to HTML-escape category or song title:\n%s", msg)
	}
	if !strings.Contains(msg, "Code &lt;Go&gt; &amp; Rust") || !strings.Contains(msg, "&lt;Song &amp; Dance&gt;") {
		t.Fatalf("tgDailyMessage missing expected escaped text:\n%s", msg)
	}
}

func TestAggBuildLongestFocusStreakAcrossGap(t *testing.T) {
	// 09:00-09:15 (3 consecutive 5-min bins = 900s focus), gap 09:15-10:00, then 10:00-10:05 (300s focus)
	export := M{
		"date": "2026-12-06",
		"buckets": M{
			"window": []any{
				M{"timestamp": "2026-12-06T09:00:00+08:00", "duration": 900.0, "data": M{"app": "Code.exe", "title": "main.go"}},
				M{"timestamp": "2026-12-06T10:00:00+08:00", "duration": 300.0, "data": M{"app": "Code.exe", "title": "main.go"}},
			},
		},
	}
	day := buildDay(export, dlDefaults(), nil)
	totals := day.G("totals").(*OM)
	got := pyF(totals.G("longest_focus_sec"))
	if got != 900.0 {
		t.Fatalf("longest_focus_sec across gap = %v, want 900", got)
	}
}

func TestAdminPasswordRateLimited(t *testing.T) {
	origCfg := conf()
	defer func() {
		cfgMu.Lock()
		cfgv = origCfg
		cfgMu.Unlock()
		failMu.Lock()
		fails = map[string][]time.Time{}
		failMu.Unlock()
	}()
	h, err := hashPassword("correct-password-123")
	if err != nil {
		t.Fatal(err)
	}
	c := cloneConfig(origCfg)
	c.Admin.PasswordHash = h
	c.Admin.Secret = "test-secret-0123456789"
	cfgMu.Lock()
	cfgv = c
	cfgMu.Unlock()

	ip := "198.51.100.77"
	failMu.Lock()
	fails = map[string][]time.Time{}
	now := time.Now()
	for i := 0; i < loginMaxFails; i++ {
		fails[ip] = append(fails[ip], now)
	}
	failMu.Unlock()

	req := httptest.NewRequest("POST", "http://example.com/api/admin/password", strings.NewReader(`{"old":"wrong","new":"new-password-123"}`))
	req.RemoteAddr = ip + ":12345"
	req.Header.Set("X-HL-Admin", "1")
	rec := httptest.NewRecorder()
	adminPassword(rec, req)
	if rec.Code != 429 {
		t.Fatalf("adminPassword when IP blocked = %d, want 429", rec.Code)
	}
}

func TestStaticSecurityHeaders(t *testing.T) {
	origWeb := webDir
	defer func() { webDir = origWeb }()
	webDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html><title>{{HL_FULL_TITLE}}</title></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "http://example.com/", nil)
	rec := httptest.NewRecorder()
	serveStatic(rec, req)
	if rec.Code != 200 {
		t.Fatalf("serveStatic status = %d", rec.Code)
	}
	if rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q, want SAMEORIGIN", rec.Header().Get("X-Frame-Options"))
	}
	if rec.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Fatalf("Referrer-Policy = %q", rec.Header().Get("Referrer-Policy"))
	}
}

func TestVideosWallRefreshCooldown(t *testing.T) {
	origCfg := conf()
	wallMu.Lock()
	origData, origAt, origForceAt := wallData, wallAt, wallForceAt
	wallData, wallAt, wallForceAt = nil, time.Time{}, time.Time{}
	wallMu.Unlock()
	defer func() {
		setConfig(origCfg)
		wallMu.Lock()
		wallData, wallAt, wallForceAt = origData, origAt, origForceAt
		wallMu.Unlock()
	}()

	var hits atomic.Int32
	mockJF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/Users"):
			_, _ = w.Write([]byte(`[{"Id":"u1","Name":"tester"}]`))
		default:
			_, _ = w.Write([]byte(`{"Items":[{"Id":"item00001","Name":"Demo Anime","RecursiveItemCount":12,"UserData":{"Played":true,"UnplayedItemCount":0}}]}`))
		}
	}))
	defer mockJF.Close()

	c := cloneConfig(origCfg)
	c.Bangumi.User = ""
	c.Jellyfin.URL = mockJF.URL
	c.Jellyfin.Key = "jf-test-key"
	c.Jellyfin.User = "tester"
	setConfig(c)

	// 第一次 ?refresh=1 走真实 HTTP 路由命中上游并缓存
	rec1 := httptest.NewRecorder()
	route(rec1, httptest.NewRequest("GET", "http://example.com/api/videos/wall?refresh=1", nil))
	if rec1.Code != 200 {
		t.Fatalf("first refresh status = %d: %s", rec1.Code, rec1.Body.String())
	}
	firstHits := hits.Load()
	if firstHits == 0 {
		t.Fatal("expected first /api/videos/wall?refresh=1 to query upstream")
	}

	// 冷却期内第二次 ?refresh=1 必须命中缓存，不能穿透到上游
	rec2 := httptest.NewRecorder()
	route(rec2, httptest.NewRequest("GET", "http://example.com/api/videos/wall?refresh=1", nil))
	if rec2.Code != 200 {
		t.Fatalf("second refresh status = %d", rec2.Code)
	}
	if hits.Load() != firstHits {
		t.Fatalf("refresh during cooldown penetrated upstream: hits %d -> %d", firstHits, hits.Load())
	}
}

func TestConcurrencySrvHostnameAndStatusTexts(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_ = srvHostname()
				_ = statusTextsErr()
				loadStatusTexts()
			}
		}()
	}
	wg.Wait()
}
