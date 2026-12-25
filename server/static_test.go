package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var reIndexAsset = regexp.MustCompile(`(?:href|src)="([^"]+)"`)

// 端到端验证 web/index.html 实际引用的每个本地脚本、样式、字体与图标都能经 route() 正常返回 200 及正确 MIME，
// 同时目录穿越、敏感配置与非白名单后缀一律 404。
func TestStaticOKServesSplitJS(t *testing.T) {
	origWeb := webDir
	origDir := dataDir
	defer func() {
		webDir = origWeb
		dataDir = origDir
	}()
	webDir = filepath.Join("..", "web")
	dataDir = t.TempDir()

	htmlBytes, err := os.ReadFile(filepath.Join(webDir, "index.html"))
	if err != nil {
		t.Fatalf("read web/index.html: %v", err)
	}

	seen := map[string]bool{}
	var assets []string
	for _, m := range reIndexAsset.FindAllStringSubmatch(string(htmlBytes), -1) {
		raw := strings.TrimSpace(m[1])
		if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "http://") ||
			strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "data:") {
			continue
		}
		if q := strings.IndexByte(raw, '?'); q >= 0 {
			raw = raw[:q]
		}
		p := "/" + strings.TrimPrefix(raw, "/")
		if !seen[p] {
			seen[p] = true
			assets = append(assets, p)
		}
	}
	if len(assets) < 10 {
		t.Fatalf("parsed too few assets from web/index.html: %v", assets)
	}

	for _, p := range append([]string{"/", "/index.html", "/stats.js"}, assets...) {
		rec := httptest.NewRecorder()
		route(rec, httptest.NewRequest("GET", "http://example.com"+p, nil))
		if rec.Code != 200 {
			t.Errorf("%s 返回 %d，应该是 200", p, rec.Code)
			continue
		}
		ct := rec.Header().Get("Content-Type")
		switch {
		case strings.HasSuffix(p, ".js") && !strings.HasPrefix(ct, "text/javascript"):
			t.Errorf("%s Content-Type = %q，应为 text/javascript", p, ct)
		case strings.HasSuffix(p, ".css") && !strings.HasPrefix(ct, "text/css"):
			t.Errorf("%s Content-Type = %q，应为 text/css", p, ct)
		case strings.HasSuffix(p, ".woff2") && ct != "font/woff2":
			t.Errorf("%s Content-Type = %q，应为 font/woff2", p, ct)
		}
	}

	for _, p := range []string{"/js/../data/config.json", "/js/a.txt", "/js/sub/a.js", "/js/.js", "/app.js", "/server/main.go",
		"/style.css", "/css/../data/config.json", "/css/a.txt", "/css/sub/a.css", "/css/.css"} {
		rec := httptest.NewRecorder()
		route(rec, httptest.NewRequest("GET", "http://example.com"+p, nil))
		if rec.Code != 404 {
			t.Errorf("%s 返回 %d，应该是 404", p, rec.Code)
		}
	}
}
