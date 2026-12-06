package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRequestsAlternateAcrossBackends(t *testing.T) {
	var urls []*url.URL
	for _, name := range []string{"one", "two"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, name+" "+r.URL.Path)
		}))
		t.Cleanup(s.Close)
		u, _ := url.Parse(s.URL)
		urls = append(urls, u)
	}
	proxy := httptest.NewServer(roundRobin(urls))
	t.Cleanup(proxy.Close)

	want := []string{"one /api", "two /api", "one /api", "two /api"}
	for i, w := range want {
		resp, err := http.Get(proxy.URL + "/api")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != w {
			t.Fatalf("request %d: got %q, want %q", i, body, w)
		}
		if got := resp.Header.Get("X-Bree-Core"); got != urls[i%2].Host {
			t.Fatalf("request %d: X-Bree-Core %q, want %q", i, got, urls[i%2].Host)
		}
	}
}
