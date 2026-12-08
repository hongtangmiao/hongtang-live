package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

/* ---------------- AI 分析客户端：支持 OpenAI 兼容接口与 Gemini 原生接口 ---------------- */

var errFakeLLM = errors.New("fake")

const (
	defaultOpenAIBase  = "https://api.deepseek.com"
	defaultOpenAIModel = "deepseek-chat"
	defaultGeminiBase  = "https://generativelanguage.googleapis.com"
	defaultGeminiModel = "gemini-2.5-flash"
)

func stripFence(text string) string {
	t := pyStrip(text)
	if strings.HasPrefix(t, "```") {
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[i+1:]
		}
		if r := strings.TrimRightFunc(t, isPySpace); strings.HasSuffix(r, "```") {
			t = r[:len(r)-3]
		}
	}
	i, j := strings.Index(t, "{"), strings.LastIndex(t, "}")
	if i >= 0 && j > i {
		return t[i : j+1]
	}
	return t
}

// repairJSON：把被 token 上限截断的 JSON 尽量补完整（补引号、去掉尾巴上的逗号/冒号、补括号）
func repairJSON(t string) string {
	var out strings.Builder
	var stack []byte
	inStr, esc := false, false
	for _, ch := range t {
		out.WriteRune(ch)
		if inStr {
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	s := out.String()
	if inStr {
		s += `"`
	}
	s = strings.TrimRight(strings.TrimRightFunc(s, isPySpace), ",")
	if strings.HasSuffix(s, ":") {
		s += " null"
	}
	for strings.HasSuffix(s, "，") {
		s = strings.TrimSuffix(s, "，")
	}
	for i := len(stack) - 1; i >= 0; i-- {
		s += string(stack[i])
	}
	return s
}

func parseJSONLoose(text string) *OM {
	raw := stripFence(text)
	for _, cand := range []string{raw, repairJSON(raw)} {
		if v, err := pyLoads([]byte(cand)); err == nil {
			if o, ok := v.(*OM); ok {
				return o
			}
		}
	}
	idx := len(raw)
	for i := 0; i < 40; i++ {
		idx = strings.LastIndex(raw[:idx], "}")
		if idx < 0 {
			break
		}
		if v, err := pyLoads([]byte(raw[:idx+1])); err == nil {
			if o, ok := v.(*OM); ok {
				return o
			}
		}
	}
	return nil
}

var llmSleep = time.Sleep // 测试里换成不睡

func analysisProvider(cfg M) string {
	p := strings.ToLower(strings.TrimSpace(dStr(cfg, "analysis", "provider")))
	if p == "gemini" {
		return "gemini"
	}
	return "openai"
}

func openaiEndpoint(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		b = defaultOpenAIBase
	}
	if strings.HasSuffix(b, "/chat/completions") {
		return b
	}
	return b + "/chat/completions"
}

func geminiEndpoint(base, model string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		b = defaultGeminiBase
	}
	m := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if m == "" {
		m = defaultGeminiModel
	}
	prefix := b + "/v1beta"
	if strings.HasSuffix(b, "/v1beta") || strings.HasSuffix(b, "/v1") {
		prefix = b
	}
	return prefix + "/models/" + url.PathEscape(m) + ":generateContent"
}

func parseOpenAIReply(rb []byte) (content, finish, used string, truncated bool, err error) {
	var payload struct {
		Choices []struct {
			Message      struct{ Content string } `json:"message"`
			FinishReason string                   `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			TotalTokens any `json:"total_tokens"`
		} `json:"usage"`
	}
	if err = json.Unmarshal(rb, &payload); err != nil {
		return "", "", "?", false, err
	}
	if len(payload.Choices) > 0 {
		content, finish = payload.Choices[0].Message.Content, payload.Choices[0].FinishReason
	}
	used = "?"
	if payload.Usage.TotalTokens != nil {
		used = pyStr(pyJSONVal(payload.Usage.TotalTokens))
	}
	return content, finish, used, finish == "length", nil
}

func parseGeminiReply(rb []byte) (content, finish, used string, truncated bool, err error) {
	var payload struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		UsageMetadata struct {
			TotalTokenCount any `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err = json.Unmarshal(rb, &payload); err != nil {
		return "", "", "?", false, err
	}
	if len(payload.Candidates) > 0 {
		c := payload.Candidates[0]
		finish = c.FinishReason
		var mainParts, allParts []string
		for _, p := range c.Content.Parts {
			if p.Text == "" {
				continue
			}
			allParts = append(allParts, p.Text)
			if !p.Thought {
				mainParts = append(mainParts, p.Text)
			}
		}
		if len(mainParts) > 0 {
			content = strings.Join(mainParts, "")
		} else {
			content = strings.Join(allParts, "")
		}
	}
	used = "?"
	if payload.UsageMetadata.TotalTokenCount != nil {
		used = pyStr(pyJSONVal(payload.UsageMetadata.TotalTokenCount))
	}
	return content, finish, used, finish == "MAX_TOKENS", nil
}

func chatJSON(cfg M, system, user string) (*OM, error) {
	if os.Getenv("HL_FAKE_LLM") == "1" {
		return nil, errFakeLLM
	}
	provider := analysisProvider(cfg)
	var key, endpoint, model string
	if provider == "gemini" {
		key = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
		if key == "" {
			key = strings.TrimSpace(dStr(cfg, "analysis", "gemini_api_key"))
		}
		if key == "" {
			return nil, errors.New("未配置 Gemini API Key，请在设置页填写或配置环境变量 GEMINI_API_KEY")
		}
		model = or(strings.TrimSpace(dStr(cfg, "analysis", "gemini_model")), defaultGeminiModel)
		endpoint = geminiEndpoint(dStr(cfg, "analysis", "gemini_api_base"), model)
	} else {
		key = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
		if key == "" {
			key = strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
		}
		if key == "" {
			key = strings.TrimSpace(dStr(cfg, "analysis", "api_key"))
		}
		if key == "" {
			return nil, errors.New("未配置 OpenAI 兼容接口 API Key，请在设置页填写或配置环境变量")
		}
		model = or(strings.TrimSpace(dStr(cfg, "analysis", "model")), defaultOpenAIModel)
		endpoint = openaiEndpoint(dStr(cfg, "analysis", "api_base"))
	}

	tokens := dInt(cfg, 8000, "analysis", "max_output_tokens")
	if tokens <= 0 {
		tokens = 8000
	}
	temp := 0.5
	if v, ok := pyFloat(dget(cfg, "analysis", "temperature")); ok {
		temp = v
	}
	timeout := time.Duration(dInt(cfg, 240, "analysis", "timeout_sec")) * time.Second

	last := ""
	for attempt := 0; attempt < 3; attempt++ {
		var body *OM
		if provider == "gemini" {
			body = NewOM(
				"systemInstruction", NewOM("parts", []any{NewOM("text", system)}),
				"contents", []any{NewOM("role", "user", "parts", []any{NewOM("text", user)})},
				"generationConfig", NewOM(
					"temperature", temp,
					"maxOutputTokens", int64(tokens),
					"responseMimeType", "application/json",
				),
			)
		} else {
			body = NewOM("model", model, "messages", []any{NewOM("role", "system", "content", system), NewOM("role", "user", "content", user)},
				"temperature", temp, "max_tokens", int64(tokens), "response_format", NewOM("type", "json_object"), "stream", false)
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(pyDumps(body, -1)))
		if err != nil {
			cancel()
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if provider == "gemini" {
			req.Header.Set("x-goog-api-key", key)
		} else {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		if attempt > 0 {
			req.Close = true
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			last = "网络错误：" + strings.ReplaceAll(err.Error(), key, "***")
			if attempt < 2 {
				llmSleep(time.Duration(5*(attempt+1)) * time.Second)
				continue
			}
			break
		}
		rb, rerr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		cancel()
		if rerr != nil {
			last = "网络错误：" + rerr.Error()
			if attempt < 2 {
				llmSleep(time.Duration(5*(attempt+1)) * time.Second)
				continue
			}
			break
		}
		if resp.StatusCode != 200 {
			last = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.ReplaceAll(runeCut(string(rb), 300), key, "***"))
			if (resp.StatusCode == 429 || resp.StatusCode >= 500 && resp.StatusCode <= 504) && attempt < 2 {
				llmSleep(time.Duration(5*(attempt+1)) * time.Second)
				continue
			}
			break
		}
		var content, finish, used string
		var truncated bool
		if provider == "gemini" {
			content, finish, used, truncated, err = parseGeminiReply(rb)
		} else {
			content, finish, used, truncated, err = parseOpenAIReply(rb)
		}
		if err != nil {
			last = "返回不是合法 JSON：" + err.Error()
			break
		}
		dlLog(fmt.Sprintf("模型(%s/%s)返回 %d 字，tokens=%s，finish=%s，max_tokens=%d", provider, model, pyLen(content), used, or(finish, "?"), tokens))
		var data *OM
		if content != "" {
			data = parseJSONLoose(content)
		}
		if data != nil {
			if truncated {
				dlLog("注意：这次输出被 token 上限截断，已从残缺 JSON 里救回部分字段")
			}
			return data, nil
		}
		last = fmt.Sprintf("第 %d 次输出不是合法 JSON（finish=%s，%d 字）", attempt+1, or(finish, "?"), pyLen(content))
		if attempt < 2 {
			tokens = minInt(16000, tokens*2)
			temp = maxF(0.2, pyF(pyRoundN(temp-0.15, 2)))
			dlLog(fmt.Sprintf("%s，把 max_tokens 提到 %d 重试", last, tokens))
			llmSleep(3 * time.Second)
			continue
		}
		break
	}
	if last == "" {
		last = "未知错误"
	}
	return nil, errors.New(last)
}
