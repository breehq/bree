// Command router-bridge forwards plain HTTP on loopback to Substrate's router over mTLS.
//
// The router asks for a client certificate but doesn't list Ed25519 among its signature
// algorithms, while Substrate's pod-identity CA signs with Ed25519. Go's TLS client sends
// the certificate anyway; Erlang/OTP's refuses to. This bridge lets a dev core reach
// runners until that's fixed upstream. It listens on loopback only: anything that can
// reach it can reach every sandbox.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:18446", "loopback address to serve plain HTTP on")
	router := flag.String("router", "localhost:18444", "the router's address (a port-forward)")
	serverName := flag.String("server-name", "atenet-router.ate-system.svc", "the router's TLS name")
	identity := flag.String("identity", ".dev/core-identity", "directory with ca.pem and router.pem")
	flag.Parse()

	host, _, err := net.SplitHostPort(*listen)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatalf("-listen must be a loopback address, got %q", *listen)
	}
	caPEM, err := os.ReadFile(filepath.Join(*identity, "ca.pem"))
	if err != nil {
		log.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		log.Fatal("ca.pem has no certificates")
	}
	certFile := filepath.Join(*identity, "router.pem")

	transport := &http.Transport{
		ForceAttemptHTTP2: false,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: *serverName,
			// Read per handshake so a refreshed certificate is picked up.
			GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
				c, err := tls.LoadX509KeyPair(certFile, certFile)
				return &c, err
			},
		},
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "https", Host: *router})
			r.Out.Host = *serverName
		},
		Transport:     transport,
		FlushInterval: -1,
	}
	log.Printf("router-bridge: http://%s → https://%s (%s)", *listen, *router, *serverName)
	log.Fatal(http.ListenAndServe(*listen, proxy))
}
