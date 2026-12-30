package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("IHUB_CONFIG_DIR", dir)
	return dir
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}
	return m
}

func TestLookupFullEntryOffline(t *testing.T) {
	isolateConfig(t)
	var gotPath, gotUA, gotLang string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotUA, gotLang = r.URL.Path, r.Header.Get("User-Agent"), r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>一鼓作气 (yī gǔ zuò qì) &amp; 释义</title>
<script>if (1 < 2) { console.log('拼音 meta-badge'); }</script>
<style>.meta-row{color:red}</style>
</head><body>
<div class="meta-row"><span class="meta-badge">拼音</span><span>yī gǔ zuò qì</span></div>
<div class="meta-row"><span class="meta-badge meta-badge-strong">注音</span><span> ㄧˇ ㄍㄨˇ ㄗㄨㄛˋ ㄑㄧˋ | </span></div>
<div class="meta-row"><span class="meta-badge">部首</span><span>氣</span><span> | </span></div>
<div class="meta-row"><span class="meta-badge">笔画</span><span>12</span></div>
<div class="meta-row"><span class="meta-badge">拼音</span><span>yī gǔ zuò qì</span></div>
<div class="meta-row"><span class="meta-badge">长注</span><span>` + strings.Repeat("长", 81) + `</span></div>
<div class="meta-row"><span class="meta-badge">空值</span><span> | </span></div>
<div class="other"><span class="meta-badge">部首</span><span>WRONG</span></div>
<div class="xxjs-item__def">比喻趁劲头大的时候鼓起干劲，一口气把事情做完。<b>出自</b>《左传》</div>
<div class="xxjs-item__def"><script>bad()</script> 后多指趁有利形势把事情做完 &amp; 再休整。</div>
<span class="xxjs-english__text">to get something done in one go</span>
</body></html>`))
	}))
	defer srv.Close()

	h := newHandler(newZdicClient(srv.URL))
	req := httptest.NewRequest(http.MethodGet, "/api/zdic?q="+`%E4%B8%80%E9%BC%93%E4%BD%9C%E6%B0%94`, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(gotPath, "/hans/") {
		t.Errorf("path = %q, want /hans/ prefix", gotPath)
	}
	if gotUA != userAgent || gotLang != "zh-CN,zh;q=0.9" {
		t.Errorf("headers UA=%q Lang=%q", gotUA, gotLang)
	}
	body := decodeBody(t, rec)
	if body["ok"] != true {
		t.Fatalf("body = %v", body)
	}
	r := body["result"].(map[string]any)
	if r["found"] != true || r["word"] != "一鼓作气" || r["source"] != "zdic.net" {
		t.Errorf("unexpected base fields: %v", r)
	}
	if r["pinyin"] != "yī gǔ zuò qì" || r["zhuyin"] != "ㄧˇ ㄍㄨˇ ㄗㄨㄛˋ ㄑㄧˋ" {
		t.Errorf("pinyin=%q zhuyin=%q", r["pinyin"], r["zhuyin"])
	}
	if r["title"] != "一鼓作气 (yī gǔ zuò qì) & 释义" {
		t.Errorf("title = %q", r["title"])
	}
	if r["english"] != "to get something done in one go" {
		t.Errorf("english = %q", r["english"])
	}
	meta := r["meta"].([]any)
	// 5 non-duplicate pairs; duplicate (拼音, ...) and >80 rune value and outside-row badge excluded.
	if len(meta) != 4 {
		t.Fatalf("meta len = %d, want 4: %v", len(meta), meta)
	}
	if meta[2].([]any)[0] != "部首" || meta[2].([]any)[1] != "氣" {
		t.Errorf("meta[2] = %v", meta[2])
	}
	defs := r["definitions"].([]any)
	if len(defs) != 2 || !strings.Contains(defs[0].(string), "《左传》") || strings.Contains(defs[1].(string), "bad()") {
		t.Errorf("definitions = %v", defs)
	}
}

func TestTraditionalAndDetailFallback(t *testing.T) {
	isolateConfig(t)
	gotPath := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`<html><head><title>漢字</title></head><body>
<div class="word-pronun-row"><span class="meta-badge">拼音</span><span>hàn zì</span></div>
<div class="xxjs-item__text">漢字詳解釋義</div>
</body></html>`))
	}))
	defer srv.Close()

	h := newHandler(newZdicClient(srv.URL))
	for _, v := range []string{"true", "1", "TRUE"} {
		req := httptest.NewRequest(http.MethodGet, "/api/zdic?q=%E6%BC%A2%E5%AD%97&traditional="+v, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.HasPrefix(gotPath, "/hant/") {
			t.Fatalf("traditional=%s status=%d path=%q", v, rec.Code, gotPath)
		}
		r := decodeBody(t, rec)["result"].(map[string]any)
		defs := r["definitions"].([]any)
		if r["pinyin"] != "hàn zì" || len(defs) != 1 || defs[0] != "漢字詳解釋義" {
			t.Errorf("detail fallback failed: %v", r)
		}
	}
}

func TestNotFound404AndUnparseable(t *testing.T) {
	isolateConfig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "empty") {
			_, _ = w.Write([]byte(`<html><head><title>No entry</title></head><body>nothing here</body></html>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	h := newHandler(newZdicClient(srv.URL))
	for _, q := range []string{"missing", "empty"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/zdic?q="+q, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("q=%s status = %d, want 200", q, rec.Code)
		}
		r := decodeBody(t, rec)["result"].(map[string]any)
		if r["found"] != false {
			t.Errorf("q=%s found = %v, want false", q, r["found"])
		}
		if len(r["meta"].([]any)) != 0 || len(r["definitions"].([]any)) != 0 {
			t.Errorf("expected empty meta/definitions: %v", r)
		}
		if !strings.HasPrefix(r["url"].(string), srv.URL+"/hans/") {
			t.Errorf("url = %q", r["url"])
		}
	}
}

func TestErrorsBilingual(t *testing.T) {
	isolateConfig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	h := newHandler(newZdicClient(srv.URL))
	req := httptest.NewRequest(http.MethodGet, "/api/zdic?q=%E4%BD%A0", nil)
	req.Header.Set("X-IHub-Locale", "zh-CN")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	b := decodeBody(t, rec)
	if rec.Code != http.StatusBadRequest || b["ok"] != false || b["error"] != "zdic.net 返回 HTTP 500" || b["hint"] != "检查网络是否能访问 zdic.net" {
		t.Errorf("unexpected http error body: %v", b)
	}

	// Missing/empty word in English.
	req = httptest.NewRequest(http.MethodGet, "/api/zdic?q=%20%20", nil)
	req.Header.Set("X-IHub-Locale", "en")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	b = decodeBody(t, rec)
	if rec.Code != http.StatusBadRequest || b["error"] != "Enter a character or word to look up" {
		t.Errorf("unexpected empty word body: %v", b)
	}

	// Network failure.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	req = httptest.NewRequest(http.MethodGet, "/api/zdic?q=test", nil)
	req.Header.Set("X-IHub-Locale", "en")
	rec = httptest.NewRecorder()
	newHandler(newZdicClient(deadURL)).ServeHTTP(rec, req)
	b = decodeBody(t, rec)
	if rec.Code != http.StatusBadRequest || !strings.HasPrefix(b["error"].(string), "Failed to reach zdic.net:") {
		t.Errorf("unexpected network error body: %v", b)
	}
}

func TestSettingsAndAssets(t *testing.T) {
	cfgDir := isolateConfig(t)
	if err := os.WriteFile(filepath.Join(cfgDir, "ihub.yaml"), []byte("locale: en\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plugDir := t.TempDir()
	t.Setenv("IHUB_PLUGIN_DIR", plugDir)
	if err := os.MkdirAll(filepath.Join(plugDir, "panel"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "panel", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(plugDir, "secret.txt")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newHandler(newZdicClient("http://127.0.0.1:1"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	b := decodeBody(t, rec)
	if b["ok"] != true || b["settings"].(map[string]any)["ui_language"] != "en" {
		t.Errorf("settings = %v", b)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/zdic/assets/app.js", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/javascript; charset=utf-8" || rec.Body.String() != "console.log(1)" {
		t.Errorf("asset resp: code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	// Direct handler invocation with traversal path value.
	req := httptest.NewRequest(http.MethodGet, "/api/zdic/assets/../secret.txt", nil)
	req.SetPathValue("name", "../secret.txt")
	rec = httptest.NewRecorder()
	serveAsset(rec, req)
	if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("traversal leaked: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/zdic/assets/missing.css", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing asset status = %d, want 404", rec.Code)
	}
}
