package main

import (
	"net/http"
	"net/url"
	"strings"
)

// clientHeader is part of every call the runtime of Wails makes. A page from
// elsewhere cannot add it: the browser asks the app for permission first, and
// the app never gives it.
const clientHeader = "x-wails-client-id"

// onlyOwnPages rejects calls of Go functions by pages that are not part of the
// app. Wails 3.2.0 accepts them from every page that gets into a window, for
// example with a link that the user drops there.
func onlyOwnPages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Everything else below /wails/ are files. Wails also accepts calls with GET.
		call := strings.HasPrefix(r.URL.Path, "/wails/runtime") || strings.HasPrefix(r.URL.Path, "/wails/stream")
		if call && !fromOwnPage(r) {
			http.Error(w, "this page may not call the app", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func fromOwnPage(r *http.Request) bool {
	if r.Header.Get(clientHeader) == "" {
		return false
	}
	// Not every web view sends these, but a wrong one is proof enough.
	for _, name := range []string{"Origin", "Referer"} {
		if value := r.Header.Get(name); value != "" {
			if page, err := url.Parse(value); err != nil || page.Host != r.Host {
				return false
			}
		}
	}
	return true
}
