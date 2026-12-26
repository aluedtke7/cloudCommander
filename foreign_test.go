package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlyOwnPagesCallGo(t *testing.T) {
	const own, foreign = "wails://localhost", "https://example.com"
	tests := map[string]struct {
		method, path string
		header       map[string]string
		want         int
	}{
		"own page":                {"POST", "/wails/runtime", map[string]string{clientHeader: "x", "Referer": own + "/"}, http.StatusOK},
		"own page, no referer":    {"POST", "/wails/runtime", map[string]string{clientHeader: "x"}, http.StatusOK},
		"own page, with origin":   {"POST", "/wails/runtime", map[string]string{clientHeader: "x", "Origin": own}, http.StatusOK},
		"a simple request":        {"POST", "/wails/runtime", map[string]string{"Content-Type": "text/plain"}, http.StatusForbidden},
		"foreign origin":          {"POST", "/wails/runtime", map[string]string{clientHeader: "x", "Origin": foreign}, http.StatusForbidden},
		"origin without a name":   {"POST", "/wails/runtime", map[string]string{clientHeader: "x", "Origin": "null"}, http.StatusForbidden},
		"foreign referer":         {"POST", "/wails/runtime", map[string]string{clientHeader: "x", "Referer": foreign + "/a"}, http.StatusForbidden},
		"an image":                {"GET", "/wails/runtime?object=0&method=0", nil, http.StatusForbidden},
		"asking for permission":   {"OPTIONS", "/wails/runtime", map[string]string{"Origin": foreign}, http.StatusForbidden},
		"a stream":                {"GET", "/wails/stream/1", nil, http.StatusForbidden},
		"the pages and the files": {"GET", "/index.html", nil, http.StatusOK},
		"the script of Wails":     {"HEAD", "/wails/custom.js", nil, http.StatusOK},
	}
	handler := onlyOwnPages(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, tt.path, nil)
			r.Host = "localhost"
			for key, value := range tt.header {
				r.Header.Set(key, value)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Errorf("status %d, want %d", w.Code, tt.want)
			}
		})
	}
}
