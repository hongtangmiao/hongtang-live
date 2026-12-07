package main

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func send(w http.ResponseWriter, code int, body []byte, hdr map[string]string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	for k, v := range hdr {
		h.Set(k, v)
	}
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func sendText(w http.ResponseWriter, code int, s string) {
	send(w, code, []byte(s), map[string]string{"Content-Type": "text/plain; charset=utf-8"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	send(w, code, jsonBytes(v), map[string]string{"Content-Type": "application/json; charset=utf-8"})
}

// crossOrigin：带了 Origin 且非同源 http(s)（含 Origin: null 等异常值）一律拒绝
func crossOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
		return true
	}
	return false
}

var errBodyTooLarge = errors.New("body too large")

func readBody(r *http.Request, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errBodyTooLarge
	}
	return b, nil
}
