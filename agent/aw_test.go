package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAWMultiWebBuckets(t *testing.T) {
	now := time.Now().UTC()
	oldTS := now.Add(-60 * time.Second).Format(time.RFC3339)
	newTS := now.Add(-10 * time.Second).Format(time.RFC3339)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/0/info":
			_ = json.NewEncoder(w).Encode(awInfo{Hostname: "pc", Version: "0.12"})
		case "/api/0/buckets/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"aw-watcher-window_pc":     map[string]any{},
				"aw-watcher-afk_pc":        map[string]any{},
				"aw-watcher-web-edge_pc":   map[string]any{},
				"aw-watcher-web-chrome_pc": map[string]any{},
			})
		case "/api/0/buckets/aw-watcher-web-edge_pc/events":
			_ = json.NewEncoder(w).Encode([]awEvent{{Timestamp: oldTS, Duration: 5, Data: map[string]any{"url": "https://edge.example.com"}}})
		case "/api/0/buckets/aw-watcher-web-chrome_pc/events":
			_ = json.NewEncoder(w).Encode([]awEvent{{Timestamp: newTS, Duration: 5, Data: map[string]any{"url": "https://chrome.example.com"}}})
		default:
			_ = json.NewEncoder(w).Encode([]awEvent{})
		}
	}))
	defer srv.Close()

	aw := newAW(srv.URL)
	// LatestURL 应跨多个 aw-watcher-web* bucket 选最近的一条（chrome 比 edge 新，尽管 chrome bucket 名更长）
	eq(t, "LatestURL 选最新 bucket", aw.LatestURL(), "https://chrome.example.com")

	// ExportDay 应合并所有 aw-watcher-web* bucket 的事件
	raw, counts, err := aw.ExportDay(now)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "合并两个 web bucket 的事件", counts["web"], 2)
	var ex awExport
	if err := json.Unmarshal(raw, &ex); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ex.BucketIDs["web"], "aw-watcher-web-edge_pc") || !strings.Contains(ex.BucketIDs["web"], "aw-watcher-web-chrome_pc") {
		t.Errorf("bucket_ids.web 应包含全部 web bucket: %q", ex.BucketIDs["web"])
	}
}

func TestAWTodaySyncSchedule(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	t10 := time.Date(2026, 12, 8, 10, 0, 0, 0, loc)
	eq(t, "首次上传当天快照", shouldUploadToday(t10, time.Time{}, ""), true)
	eq(t, "10 分钟后无需重复上传", shouldUploadToday(t10.Add(10*time.Minute), t10, "2026-12-08"), false)
	eq(t, "60 分钟后增量上传", shouldUploadToday(t10.Add(60*time.Minute), t10, "2026-12-08"), true)
	t2340 := time.Date(2026, 12, 8, 23, 40, 0, 0, loc)
	t2352 := time.Date(2026, 12, 8, 23, 52, 0, 0, loc)
	eq(t, "23:50 后强制补传一次", shouldUploadToday(t2352, t2340, "2026-12-08"), true)
	eq(t, "23:50 后已传过不再重复", shouldUploadToday(t2352.Add(3*time.Minute), t2352, "2026-12-08"), false)
	eq(t, "零点后缩短轮询为 2 分钟", awNextWait(time.Date(2026, 12, 8, 0, 5, 0, 0, loc)), 2*time.Minute)
	eq(t, "23:55 缩短轮询为 2 分钟", awNextWait(t2352), 2*time.Minute)
	eq(t, "白天正常轮询为 5 分钟", awNextWait(t10), 5*time.Minute)
}
