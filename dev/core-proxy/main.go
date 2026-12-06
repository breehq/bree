// Command core-proxy spreads HTTP requests across local core nodes, round robin,
// so a client's calls land on every node. It retries nothing: a node that's down
// fails the requests sent to it.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:4090", "loopback address to listen on")
	backends := flag.String("backends", "http://127.0.0.1:4100,http://127.0.0.1:4200", "core nodes' URLs, comma-separated")
	flag.Parse()

	host, _, err := net.SplitHostPort(*listen)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatalf("-listen must be a loopback address, got %q", *listen)
	}
	var urls []*url.URL
	for _, b := range strings.Split(*backends, ",") {
		u, err := url.Parse(strings.TrimSpace(b))
		if err != nil || u.Host == "" {
			log.Fatalf("bad backend %q", b)
		}
		urls = append(urls, u)
	}
	log.Printf("core-proxy: http://%s → %s", *listen, *backends)
	log.Fatal(http.ListenAndServe(*listen, roundRobin(urls)))
}

// roundRobin sends each request to the next backend and names it in X-Bree-Core.
func roundRobin(backends []*url.URL) http.Handler {
	proxies := make([]*httputil.ReverseProxy, len(backends))
	for i, b := range backends {
		proxies[i] = &httputil.ReverseProxy{
			Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(b)
				r.SetXForwarded()
			},
			ModifyResponse: func(resp *http.Response) error {
				resp.Header.Set("X-Bree-Core", b.Host)
				return nil
			},
			FlushInterval: -1,
		}
	}
	var next atomic.Uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxies[(next.Add(1)-1)%uint64(len(proxies))].ServeHTTP(w, r)
	})
}
