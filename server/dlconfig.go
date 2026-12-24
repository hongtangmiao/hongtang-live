package main

import (
	"encoding/json"
	"strconv"
	"strings"
)

/*
 * 活动、隐私规则、日报与健康同步的默认配置与辅助读取函数（顶层字段直接存在 data/config.json 里）。
 */

const dlDefaultsJSON = `{
 "analysis": {"enabled": true, "provider": "openai", "persona": "whale", "api_base": "https://api.deepseek.com", "api_key": "", "model": "deepseek-chat",
   "gemini_api_base": "https://generativelanguage.googleapis.com", "gemini_api_key": "", "gemini_model": "gemini-2.5-flash",
   "daily_system_prompt": "", "daily_user_prompt": "", "weekly_system_prompt": "", "weekly_user_prompt": "",
   "max_output_tokens": 8000, "temperature": 0.5, "timeout_sec": 240, "daily_time": "00:10", "weekly_time": "Mon 00:40"},
 "report": {"title_max_chars": 80, "max_timeline_rows": 300, "max_payload_chars": 26000, "top_apps": 15,
   "top_domains": 15, "max_sessions": 25, "ocr_chars_per_screen": 240, "max_screens": 400},
 "privacy": {
   "secret_apps": ["1password", "bitwarden", "keepass", "lastpass", "keepassxc", "网银", "银行", "支付宝", "微信支付", "云闪付", "数字人民币", "证券", "券商",
     "icbcebank", "mwicbc", "authenticator", "验证器", "身份证", "国家网络身份认证", "安全隐私中心", "密码"],
   "hide_title_apps": ["wechat", "微信", "qq", "tim", "feishu", "飞书", "dingtalk", "钉钉", "outlook", "thunderbird", "foxmail", "mail",
     "telegram", "unigram", "discord", "quicklook", "bandizip", "excel"],
   "browser_apps": ["chrome", "msedge", "edge", "firefox", "brave", "arc", "vivaldi", "opera", "chromium", "librewolf", "zen", "floorp", "safari"]},
 "live": {"enabled": true, "public_show_title": false, "stale_sec": 180, "poll_sec": 10, "segment_gap_sec": 120, "max_rows": 60},
 "telegram": {"enabled": false, "bot_token": "", "chat_id": "", "send_daily": true, "send_weekly": false},
 "health": {"public": true, "icu": {"enabled": false, "api_key": "", "athlete_id": "", "poll_min": 30, "days": 14}},
 "music": {"enabled": true},
 "app_names": {"code": "VS Code", "chrome": "Chrome", "msedge": "Edge", "firefox": "Firefox", "explorer": "文件管理器", "wechat": "微信",
   "qq": "QQ", "potplayermini64": "PotPlayer", "photoshop": "Photoshop", "bilibili": "哔哩哔哩"},
 "categories": [
   {"name": "写代码", "patterns": [
     "(?im)^code(\\.exe)?$|visual studio code|vscode|cursor|pycharm|intellij|webstorm|goland|sublime|notepad\\+\\+|antigravity|deepseek|workbuddy|amazon quick|aws quick|qoder|gemini|千问|chatgpt",
     "(?i)powershell|cmd\\.exe|windowsterminal|windows terminal|mintty|wsl|putty|tabby|mobaxterm|termux|vmware|windows app",
     "(?i)github|gitlab|stack overflow|cloudflare|fnos|astrbot|nginx proxy manager|openclash|activitywatch|\\.py\\b|\\.ts\\b|\\.rs\\b|\\.go\\b|\\.java\\b|\\.ps1\\b|\\.json\\b|\\.toml\\b"]},
   {"name": "游戏", "patterns": [
     "(?i)三角洲|deltaforce|delta_force|鼠鼠工具|异环|htgame|ntegame|neverness|starrail|崩坏|星穹|绝区零|zenless|星布谷地|petitplanet|生死狙击|hallclient|ssjj2|原神|genshin",
     "(?i)steam|wegame|starward|米哈游启动器|epicgames|artemis|ace-helper|ace-tray|zfgamebrowser|betopgame|controllermeta|kunpenghaptics"]},
   {"name": "听歌", "patterns": ["(?i)mygo|folia|cloudmusic|网易云音乐|spotify|qq音乐|酷狗"]},
   {"name": "创作", "patterns": ["(?im)photoshop|illustrator|indesign|blender|premiere|after effects|davinci|^resolve(\\.exe)?$|psd2live|figma|clip studio|krita|sai2|aseprite|obs64|obs\\b|vtube studio|audition"]},
   {"name": "沟通", "patterns": ["(?im)wechat|微信|qq\\.exe|^qq$|telegram|unigram|discord|feishu|飞书|dingtalk|钉钉|slack|畅连|outlook|thunderbird|foxmail|(?<![a-z])gmail(?![a-z])|qq邮箱|邮件|收件箱|inbox|(?<![a-z])mail(?![a-z])|短信|^信息$|^电话$|^联系人$"]},
   {"name": "娱乐", "patterns": ["(?im)bilibili|哔哩哔哩|优酷|yamby|dandanplay|弹弹play|dd监控室|huya|虎牙|jellyfin|potplayer|媒体播放器|视频播放器|雷鸟|youtube|netflix|twitch|抖音|douyin|tiktok|^x$|(?<![a-z0-9-])x\\.com|twitter|weibo|微博|贴吧|reddit|小红书|知乎|米游社|v次元|酷安"]},
   {"name": "工具", "patterns": [
     "(?im)explorer|文件管理器|文件管理|文件极客|我的文件|^文件$|mt管理器|livecaptions|sokuji|mtool|renpythief|notepad|备忘录|winword|excel|powerpnt|wps|quicklook|snippingtool|滚动截屏|bandizip|计算器|^翻译$",
     "(?i)idman|misterdownloadmanager|fn-sync-client|飞牛|百度网盘|腕连闪传|云空间|phoneexperiencehost|连接至 windows|nvidia app|gpu-z|hwinfo|msiafterburner|rtss|lghub|steelseries|macrodeck|hp smart|打印队列|wallpaperui|ip摄像头|搞机工具箱",
     "(?im)taskmgr|任务管理器|argus-admin|^argus(\\.exe)?$|(?<![a-z])mmc(?![a-z])|regedit|optionalfeatures|credentialuibroker|useriambase|openwith|system share|searchhost|shellhost|shellexperiencehost|widgetboard|系统界面|hibituninstaller|windowssandbox|zadig|spacedesk|tetrd|tap, tap|flclash|shizuku|出境易|遥测组件清理|音频管家|智慧音频|花瓣测速|智能检测|查找设备|查找中心|手势服务|google play 服务|hms core|小艺|智慧助手|智慧识屏|^设置$|acrobat|sumatrapdf|pdf|obsidian|notion|zotero|calibre|epub|kindle"]},
   {"name": "生活", "patterns": ["(?im)美团|麦当劳|淘宝闪购|必胜客|饿了么|京东|淘宝|拼多多|网易严选|闲鱼|aliexpress|google play|华为应用市场|microsoft store|华为运动健康|华为创新研究|蚂蚁阿福|我的华为|健康使用手机|智慧生活|海尔智家|德施曼智能|intervals\\.icu|gadgetbridge|高德地图|滴滴出行|中国移动|网上国网|^天气$|^日历$|^时钟$|^photos$|^图库$|^相册$|^相机$"]},
   {"name": "浏览", "patterns": ["(?im)chrome|msedge|edge|firefox|brave|arc\\.exe|opera|vivaldi|夸克|x浏览器|^浏览器$|^google$"]}
 ]
}`

const oldMailPattern = `(?i)wechat|微信|qq\.exe|telegram|discord|feishu|飞书|dingtalk|钉钉|slack|outlook|thunderbird|foxmail|邮件|mail`
const newMailPattern = `(?i)wechat|微信|qq\.exe|telegram|discord|feishu|飞书|dingtalk|钉钉|slack|outlook|thunderbird|foxmail|邮件|收件箱|inbox|(?<![a-z])mail(?![a-z])`

func dlDefaults() M {
	var m M
	if err := json.Unmarshal([]byte(dlDefaultsJSON), &m); err != nil {
		panic(err)
	}
	return m
}

// deepMerge 与 settings.deep_merge 一致：字典递归合并，其余直接覆盖
func deepMerge(base, over M) M {
	out := M{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		if vm, ok := v.(map[string]any); ok {
			if bm, ok := out[k].(map[string]any); ok {
				out[k] = deepMerge(bm, vm)
				continue
			}
		}
		out[k] = v
	}
	return out
}

// normalizeActivityMap：补默认值 + 规则迁移（浏览器名单取并集、旧版宽松邮件正则换成严格版、旧模型名修正）
func normalizeActivityMap(d M) M {
	d = deepMerge(dlDefaults(), d)
	priv := asM(d["privacy"])
	if priv == nil {
		priv = M{}
		d["privacy"] = priv
	}
	seen := map[string]bool{}
	merged := []any{}
	for _, x := range append(asA(priv["browser_apps"]), asA(asM(dlDefaults()["privacy"])["browser_apps"])...) {
		s := toStr(x)
		if !seen[s] {
			seen[s] = true
			merged = append(merged, s)
		}
	}
	priv["browser_apps"] = merged
	for _, c := range asA(d["categories"]) {
		cm := asM(c)
		if cm == nil || toStr(cm["name"]) != "沟通" {
			continue
		}
		pats := asA(cm["patterns"])
		for i, p := range pats {
			if toStr(p) == oldMailPattern {
				pats[i] = newMailPattern
			}
		}
	}
	if an := asM(d["analysis"]); an != nil {
		p := strings.ToLower(strings.TrimSpace(toStr(an["provider"])))
		if p != "gemini" {
			p = "openai"
		}
		an["provider"] = p
		an["persona"] = normalizePersona(toStr(an["persona"]))
		base := strings.ToLower(toStr(an["api_base"]))
		if toStr(an["model"]) == "deepseek-flash" && (base == "" || strings.Contains(base, "deepseek.com")) {
			an["model"] = "deepseek-chat"
		}
	}
	if lv := asM(d["live"]); lv != nil {
		delete(lv, "token")
	}
	if hl := asM(d["health"]); hl != nil {
		delete(hl, "token")
	}
	if mu := asM(d["music"]); mu != nil {
		delete(mu, "api_base")
		delete(mu, "link_base")
	}
	return d
}

func configActivityMap(c *Config) M {
	raw := M{}
	if c.Analysis != nil {
		raw["analysis"] = c.Analysis
	}
	if c.Report != nil {
		raw["report"] = c.Report
	}
	if c.Privacy != nil {
		raw["privacy"] = c.Privacy
	}
	if c.Live != nil {
		raw["live"] = c.Live
	}
	if c.Telegram != nil {
		raw["telegram"] = c.Telegram
	}
	if c.Health != nil {
		raw["health"] = c.Health
	}
	if c.Music != nil {
		raw["music"] = c.Music
	}
	if c.AppNames != nil {
		raw["app_names"] = c.AppNames
	}
	if c.Categories != nil {
		raw["categories"] = c.Categories
	}
	return raw
}

func setActivityConfig(c *Config, d M) {
	c.Analysis = asM(d["analysis"])
	c.Report = asM(d["report"])
	c.Privacy = asM(d["privacy"])
	c.Live = asM(d["live"])
	c.Telegram = asM(d["telegram"])
	c.Health = asM(d["health"])
	c.Music = asM(d["music"])
	c.AppNames = asM(d["app_names"])
	c.Categories = asA(d["categories"])
}

// migrateLegacyDaylogConfig：升级兼容——旧版 config.json 里嵌套在 "daylog" 下的配置一次性提升到顶层，避免首次启动丢密钥和规则
func migrateLegacyDaylogConfig(rawJSON []byte, c *Config) bool {
	var top map[string]json.RawMessage
	if json.Unmarshal(rawJSON, &top) != nil {
		return false
	}
	rawDL, ok := top["daylog"]
	if !ok || len(rawDL) == 0 {
		return false
	}
	var dl M
	if json.Unmarshal(rawDL, &dl) != nil || len(dl) == 0 {
		return false
	}
	if c.Analysis == nil {
		c.Analysis = asM(dl["analysis"])
	}
	if c.Report == nil {
		c.Report = asM(dl["report"])
	}
	if c.Privacy == nil {
		c.Privacy = asM(dl["privacy"])
	}
	if c.Live == nil {
		c.Live = asM(dl["live"])
	}
	if c.Telegram == nil {
		c.Telegram = asM(dl["telegram"])
	}
	if c.Health == nil {
		c.Health = asM(dl["health"])
	}
	if c.Music == nil {
		c.Music = asM(dl["music"])
	}
	if c.AppNames == nil {
		c.AppNames = asM(dl["app_names"])
	}
	if c.Categories == nil {
		c.Categories = asA(dl["categories"])
	}
	if c.Profile.Name == "" {
		if owner := strings.TrimSpace(dStr(dl, "site", "owner")); owner != "" && owner != "我" {
			c.Profile.Name = owner
		}
	}
	if c.NetEase.API == "" {
		if base := strings.TrimRight(strings.TrimSpace(dStr(dl, "music", "api_base")), "/"); base != "" {
			c.NetEase.API = base
		}
	}
	return true
}

// normalizeActivityConfig：补齐所有活动/隐私/日报默认字段；如果原本缺字段返回 true 供启动时落盘
func normalizeActivityConfig(c *Config) bool {
	missing := c.Analysis == nil || c.Report == nil || c.Privacy == nil || c.Live == nil ||
		c.Telegram == nil || c.Health == nil || c.Music == nil || c.AppNames == nil || c.Categories == nil
	n := normalizeActivityMap(configActivityMap(c))
	setActivityConfig(c, n)
	return missing
}

/* ---------- 读取规则/日报配置的小工具 ---------- */

func dlCfg() M {
	c := conf()
	if c == nil {
		return dlDefaults()
	}
	m := configActivityMap(c)
	m["site"] = M{"title": c.Site.Title}
	return m
}

func dget(m M, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = cm[k]
	}
	return cur
}

func dStr(m M, keys ...string) string {
	v := dget(m, keys...)
	if v == nil {
		return ""
	}
	return toStr(v)
}

// dTruthy：Python 的 bool(x)
func dTruthy(m M, keys ...string) bool { return truthy(dget(m, keys...)) }

// dBoolDef：键不存在时用默认值（Python 的 .get(k, default)）
func dBoolDef(m M, def bool, keys ...string) bool {
	parent := asM(dget(m, keys[:len(keys)-1]...))
	if parent == nil {
		if len(keys) == 1 {
			parent = m
		} else {
			return def
		}
	}
	v, ok := parent[keys[len(keys)-1]]
	if !ok {
		return def
	}
	return truthy(v)
}

func dInt(m M, def int, keys ...string) int {
	v := dget(m, keys...)
	if v == nil {
		return def
	}
	switch t := v.(type) {
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return def
		}
		return n
	}
	return int(toNum(v))
}

func dList(m M, keys ...string) []string {
	out := []string{}
	for _, x := range asA(dget(m, keys...)) {
		out = append(out, toStr(x))
	}
	return out
}

func ownerName() string {
	if c := conf(); c != nil {
		return or(c.Profile.Name, "我")
	}
	return "我"
}
