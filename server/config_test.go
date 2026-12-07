package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadConfigMigratesLegacyDaylog(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	legacy := `{
  "site": {"title": "MySite"},
  "profile": {"name": ""},
  "timezone": "Asia/Shanghai",
  "netease": {"api": ""},
  "daylog_db": "/daylog/data/app.db",
  "daylog_root": "/daylog",
  "daylog_writer": true,
  "daylog": {
    "site": {"owner": "旧名字"},
    "analysis": {"enabled": true, "api_key": "sk-legacy-key", "model": "deepseek-chat"},
    "telegram": {"enabled": true, "bot_token": "123:tg-legacy", "chat_id": "-10012345"},
    "health": {"public": false, "icu": {"enabled": true, "api_key": "icu-legacy", "athlete_id": "i42"}},
    "privacy": {"secret_apps": ["secret-app"], "browser_apps": ["firefox"]},
    "music": {"enabled": false, "api_base": "https://music.example.com/"},
    "app_names": {"foo": "Bar"},
    "categories": [{"name": "自定", "patterns": ["(?i)foo"]}]
  },
  "admin": {"secret": "fixed-secret-0123456789"}
}`
	if err := os.WriteFile(p, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	c, fromEnv, err := loadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	if fromEnv {
		t.Fatal("已有 config.json 不应算 fromEnv")
	}
	eq(t, "DeepSeek 密钥保留", dStr(c.Analysis, "api_key"), "sk-legacy-key")
	eq(t, "Telegram token 保留", dStr(c.Telegram, "bot_token"), "123:tg-legacy")
	eq(t, "Telegram chat_id 保留", dStr(c.Telegram, "chat_id"), "-10012345")
	eq(t, "ICU key 保留", dStr(c.Health, "icu", "api_key"), "icu-legacy")
	eq(t, "ICU athlete_id 保留", dStr(c.Health, "icu", "athlete_id"), "i42")
	eq(t, "health.public 保留", dget(c.Health, "public"), false)
	eq(t, "music.enabled 保留", dget(c.Music, "enabled"), false)
	eq(t, "privacy.secret_apps 保留", strings.Join(dList(configActivityMap(c), "privacy", "secret_apps"), ","), "secret-app")
	eq(t, "app_names 保留", dStr(c.AppNames, "foo"), "Bar")
	eq(t, "categories 保留", len(c.Categories), 1)
	eq(t, "profile.name 沿用旧 owner", c.Profile.Name, "旧名字")
	eq(t, "netease.api 沿用旧 music.api_base", c.NetEase.API, "https://music.example.com")

	// 落盘后应是扁平结构，不再残留 daylog 块
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var saved M
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if _, hasOld := saved["daylog"]; hasOld {
		t.Error("迁移落盘后不应再保留顶层 daylog 键")
	}
	if dStr(asM(saved["analysis"]), "api_key") != "sk-legacy-key" {
		t.Error("迁移落盘后 analysis.api_key 应持久化在顶层")
	}
}

func TestAdminUnifiedConfigSaveAndClearSecrets(t *testing.T) {
	setupRoot(t)
	h, err := hashPassword("test-admin-pw")
	if err != nil {
		t.Fatal(err)
	}
	c := cloneConfig(conf())
	c.Admin.PasswordHash = h
	c.Admin.Secret = "unit-test-secret-0123456789"
	cfgPath = filepath.Join(dataDir, "config.json")
	if err := commitConfig(c); err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(time.Hour).Unix()
	cookie := adminCookie + "=" + fmt.Sprintf("%d.%d.%s", exp, c.Admin.Epoch, adminSig(exp, c.Admin.Epoch))
	hdr := map[string]string{"Cookie": cookie, "X-HL-Admin": "1"}

	body := M{
		"config": M{
			"profile": M{"name": "新名字", "handle": "ht", "email": "", "links": []any{}},
			"live":    M{"public_show_title": true, "stale_sec": 240, "poll_sec": 15, "segment_gap_sec": 120},
			"music":   M{"enabled": false},
		},
		"secrets": M{"analysis.api_key": "sk-new", "telegram.bot_token": "tg-new", "bangumi.token": "bgm-new"},
		"clear":   []string{},
	}
	code, out := call(t, "POST", "/api/admin/config", "", body, hdr)
	eq(t, "统一保存 200", code, 200)
	eq(t, "profile.name 更新", dStr(asM(asM(out["config"])["profile"]), "name"), "新名字")
	eq(t, "secrets_set.analysis.api_key", asM(asM(out["config"])["secrets_set"])["analysis.api_key"], true)
	eq(t, "secrets_set.bangumi.token", asM(asM(out["config"])["secrets_set"])["bangumi.token"], true)
	eq(t, "ownerName 生效", ownerName(), "新名字")

	// 清空密钥：同时支持主配置密钥与活动/日报密钥
	code, out = call(t, "POST", "/api/admin/config", "", M{
		"config": M{},
		"clear":  []string{"analysis.api_key", "bangumi.token"},
	}, hdr)
	eq(t, "清空密钥 200", code, 200)
	eq(t, "analysis.api_key 已清空", asM(asM(out["config"])["secrets_set"])["analysis.api_key"], false)
	eq(t, "bangumi.token 已清空", asM(asM(out["config"])["secrets_set"])["bangumi.token"], false)
	eq(t, "telegram.bot_token 未受影响", asM(asM(out["config"])["secrets_set"])["telegram.bot_token"], true)
}
