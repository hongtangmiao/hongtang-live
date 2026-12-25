package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// 迁移 tests/admintest.py 的核心安全用例进入 CI 必跑的 Go 单元测试：
// 首次设置码、PBKDF2 落盘、CSRF/Origin、配置校验与 XSS 转义、头像上传、改密码踢下线（epoch+1）、伪造 cookie 拒绝。
func TestAdminSetupLoginCSRFPasswordEpochAndAvatar(t *testing.T) {
	origDir := dataDir
	origWeb := webDir
	origCfg := conf()
	origPath := cfgPath
	defer func() {
		dataDir = origDir
		webDir = origWeb
		cfgPath = origPath
		setConfig(origCfg)
		setupMu.Lock()
		setupCode = ""
		setupMu.Unlock()
		failMu.Lock()
		fails = map[string][]time.Time{}
		globalFails = nil
		failMu.Unlock()
	}()

	dataDir = t.TempDir()
	resetAppDB()
	t.Cleanup(resetAppDB)
	webDir = filepath.Join("..", "web")
	cfgPath = filepath.Join(dataDir, "config.json")
	c := &Config{}
	fillDefaults(c)
	c.Admin.PasswordHash = ""
	c.Bangumi.Token = "bgm_secret_tok_999"
	c.Jellyfin.Key = "jf_secret_key_888"
	setConfig(c)
	_ = commitConfig(c)
	initAdmin()

	setupMu.Lock()
	code := setupCode
	setupMu.Unlock()
	if code == "" {
		t.Fatal("expected initAdmin to generate setupCode")
	}

	do := func(method, path string, body any, cookies []*http.Cookie, hdr map[string]string) *httptest.ResponseRecorder {
		var rd *bytes.Reader
		if raw, ok := body.([]byte); ok {
			rd = bytes.NewReader(raw)
		} else if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, "http://example.com"+path, rd)
		req.RemoteAddr = "127.0.0.1:40001"
		for _, ck := range cookies {
			req.AddCookie(ck)
		}
		if method != "GET" {
			req.Header.Set("X-HL-Admin", "1")
			if _, ok := body.([]byte); !ok {
				req.Header.Set("Content-Type", "application/json")
			}
		}
		for k, v := range hdr {
			if v == "" {
				req.Header.Del(k)
			} else {
				req.Header.Set(k, v)
			}
		}
		rec := httptest.NewRecorder()
		route(rec, req)
		return rec
	}

	// 1. 未设置密码前：/api/admin/state 返回 setup=true，login 返回 409
	rec := do("GET", "/api/admin/state", nil, nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"setup":true`) {
		t.Fatalf("initial /api/admin/state = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do("POST", "/api/admin/login", M{"password": "anything"}, nil, nil); rec.Code != 409 {
		t.Fatalf("login before setup = %d, want 409", rec.Code)
	}

	// 2. 设置码错 -> 403；密码过短 -> 400；小写设置码正确 -> 200 且落盘为 pbkdf2 哈希
	if rec := do("POST", "/api/admin/setup", M{"code": "AAAA-AAAA", "password": "pw-test-123"}, nil, nil); rec.Code != 403 {
		t.Fatalf("wrong setup code = %d, want 403", rec.Code)
	}
	if rec := do("POST", "/api/admin/setup", M{"code": code, "password": "short"}, nil, nil); rec.Code != 400 {
		t.Fatalf("short password = %d, want 400", rec.Code)
	}
	rec = do("POST", "/api/admin/setup", M{"code": strings.ToLower(code), "password": "pw-test-123"}, nil, nil)
	if rec.Code != 200 {
		t.Fatalf("valid setup = %d: %s", rec.Code, rec.Body.String())
	}
	adminCookies := rec.Result().Cookies()
	if len(adminCookies) == 0 {
		t.Fatal("setup did not issue admin cookie")
	}
	if rec := do("POST", "/api/admin/setup", M{"code": code, "password": "pw-test-456"}, nil, nil); rec.Code != 409 {
		t.Fatalf("repeat setup = %d, want 409", rec.Code)
	}
	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCfg), "pbkdf2_sha256$200000$") || strings.Contains(string(rawCfg), "pw-test-123") {
		t.Fatal("config.json did not hash password with pbkdf2_sha256")
	}

	// 3. 读配置不泄露密钥；未登录 401；缺 X-HL-Admin 或跨站 Origin 403
	rec = do("GET", "/api/admin/config", nil, adminCookies, nil)
	if rec.Code != 200 {
		t.Fatalf("GET /api/admin/config = %d", rec.Code)
	}
	for _, leak := range []string{"bgm_secret_tok_999", "jf_secret_key_888", "pbkdf2_sha256"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("/api/admin/config leaked %q", leak)
		}
	}
	if rec := do("GET", "/api/admin/config", nil, nil, nil); rec.Code != 401 {
		t.Fatalf("unauthenticated /api/admin/config = %d, want 401", rec.Code)
	}
	if rec := do("POST", "/api/admin/config", M{"config": M{}}, adminCookies, map[string]string{"X-HL-Admin": ""}); rec.Code != 403 {
		t.Fatalf("missing X-HL-Admin = %d, want 403", rec.Code)
	}
	if rec := do("POST", "/api/admin/config", M{"config": M{}}, adminCookies, map[string]string{"Origin": "https://evil.example"}); rec.Code != 403 {
		t.Fatalf("cross-origin POST = %d, want 403", rec.Code)
	}

	// 4. 非法配置拦截（ftp / 无效时区 / javascript: 链接）+ 名字 </script> XSS 转义
	if rec := do("POST", "/api/admin/config", M{"config": M{"netease": M{"api": "ftp://x"}}}, adminCookies, nil); rec.Code != 400 {
		t.Fatalf("ftp url = %d, want 400", rec.Code)
	}
	if rec := do("POST", "/api/admin/config", M{"config": M{"timezone": "Mars/Base"}}, adminCookies, nil); rec.Code != 400 {
		t.Fatalf("bad timezone = %d, want 400", rec.Code)
	}
	if rec := do("POST", "/api/admin/config", M{"config": M{"profile": M{"name": "x", "links": []M{{"title": "bad", "url": "javascript:alert(1)"}}}}}, adminCookies, nil); rec.Code != 400 {
		t.Fatalf("javascript: link = %d, want 400", rec.Code)
	}
	if rec := do("POST", "/api/admin/config", M{"config": M{"profile": M{"name": `</script><script>alert(1)</script>`, "handle": "@alice"}}}, adminCookies, nil); rec.Code != 200 {
		t.Fatalf("save profile = %d: %s", rec.Code, rec.Body.String())
	}
	if conf().Profile.Handle != "alice" {
		t.Fatalf("handle did not strip @: %q", conf().Profile.Handle)
	}
	idx := do("GET", "/", nil, nil, nil)
	if strings.Contains(idx.Body.String(), "<script>alert(1)") {
		t.Fatal("rendered index.html did not escape </script> in profile name")
	}

	// 5. 头像上传（合法 PNG / 非图片拒绝 / DELETE 恢复）
	pngBytes := makeTestPNG(t)
	if rec := do("POST", "/api/admin/avatar", pngBytes, adminCookies, map[string]string{"Content-Type": "image/png"}); rec.Code != 200 {
		t.Fatalf("upload avatar = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do("GET", "/img/avatar.png", nil, nil, nil); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
		t.Fatalf("uploaded avatar not served: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if rec := do("POST", "/api/admin/avatar", []byte("not an image"), adminCookies, map[string]string{"Content-Type": "image/png"}); rec.Code != 400 {
		t.Fatalf("invalid avatar = %d, want 400", rec.Code)
	}
	if rec := do("DELETE", "/api/admin/avatar", nil, adminCookies, nil); rec.Code != 200 {
		t.Fatalf("delete avatar = %d", rec.Code)
	}

	// 6. 第二个设备登录后，改密码 epoch+1 踢掉其他设备；伪造 cookie 拒绝；退出登录失效
	rec2 := do("POST", "/api/admin/login", M{"password": "pw-test-123"}, nil, nil)
	if rec2.Code != 200 {
		t.Fatalf("second device login = %d", rec2.Code)
	}
	otherCookies := rec2.Result().Cookies()

	recPw := do("POST", "/api/admin/password", M{"old": "pw-test-123", "new": "pw-test-789"}, adminCookies, nil)
	if recPw.Code != 200 {
		t.Fatalf("change password = %d: %s", recPw.Code, recPw.Body.String())
	}
	newCookies := recPw.Result().Cookies()
	if rec := do("GET", "/api/admin/config", nil, newCookies, nil); rec.Code != 200 {
		t.Fatalf("current device after password change = %d, want 200", rec.Code)
	}
	if rec := do("GET", "/api/admin/config", nil, otherCookies, nil); rec.Code != 401 {
		t.Fatalf("other device after password change = %d, want 401", rec.Code)
	}
	forged := []*http.Cookie{{Name: adminCookie, Value: "9999999999.1.deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"}}
	if rec := do("GET", "/api/admin/config", nil, forged, nil); rec.Code != 401 {
		t.Fatalf("forged cookie = %d, want 401", rec.Code)
	}
	if rec := do("POST", "/api/admin/logout", M{}, newCookies, nil); rec.Code != 200 {
		t.Fatalf("logout = %d", rec.Code)
	}
}

func TestAdminDevicesHTTPFlow(t *testing.T) {
	setupDevices(t)
	c := cloneConfig(conf())
	c.Admin.PasswordHash = "pbkdf2_sha256$200000$salt$00"
	c.Admin.Secret = "admin-dev-test-secret"
	setConfig(c)

	exp := time.Now().Unix() + 3600
	ck := &http.Cookie{Name: adminCookie, Value: itoa(exp) + "." + itoa(int64(c.Admin.Epoch)) + "." + adminSig(exp, c.Admin.Epoch)}

	req := func(method, path string, body M, authed bool) (int, M) {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		r := httptest.NewRequest(method, "http://example.com"+path, rd)
		if authed {
			r.AddCookie(ck)
		}
		if method != "GET" {
			r.Header.Set("X-HL-Admin", "1")
			r.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		route(rec, r)
		var out M
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	if code, _ := req("GET", "/api/admin/devices", nil, false); code != 401 {
		t.Fatalf("unauthenticated /api/admin/devices = %d, want 401", code)
	}

	// 生成配对码 → 配对 → 列表 → 更新 → 停用 → 恢复 → 删除
	code, out := req("POST", "/api/admin/devices/pair", M{"name": "测试机"}, true)
	if code != 200 || toStr(out["code"]) == "" {
		t.Fatalf("POST /api/admin/devices/pair = %d %v", code, out)
	}
	pcode, out2 := call(t, "POST", "/api/v1/pair", "", M{"code": toStr(out["code"]), "name": "测试机", "kind": "linux", "host": "box1"}, nil)
	if pcode != 200 {
		t.Fatalf("pair = %d %v", pcode, out2)
	}
	tok := toStr(out2["token"])
	id := toStr(asM(out2["device"])["id"])

	if c2, _ := req("POST", "/api/admin/devices/update", M{"id": id, "name": "书房主机", "host": "box1", "scopes": []string{"activity", "stats"}}, true); c2 != 200 {
		t.Fatalf("update device = %d", c2)
	}
	if c2, _ := req("POST", "/api/admin/devices/revoke", M{"id": id}, true); c2 != 200 {
		t.Fatalf("revoke device = %d", c2)
	}
	if c2, _ := call(t, "GET", "/api/v1/device", tok, nil, nil); c2 != 401 {
		t.Fatalf("revoked device auth = %d, want 401", c2)
	}
	if c2, _ := req("POST", "/api/admin/devices/restore", M{"id": id}, true); c2 != 200 {
		t.Fatalf("restore device = %d", c2)
	}
	if c2, _ := call(t, "GET", "/api/v1/device", tok, nil, nil); c2 != 200 {
		t.Fatalf("restored device auth = %d, want 200", c2)
	}
	if c2, _ := req("POST", "/api/admin/devices/delete", M{"id": id}, true); c2 != 200 {
		t.Fatalf("delete device = %d", c2)
	}
	if c2, _ := call(t, "GET", "/api/v1/device", tok, nil, nil); c2 != 401 {
		t.Fatalf("deleted device auth = %d, want 401", c2)
	}
}
