// Command ingress stands where Traefik does in production, for the page-speed test (vp run web#speed): TLS and
// HTTP/2 in front of the server, with a certificate of its own. Without it Chrome speaks HTTP/1.1, six files at a
// time, and a page of many small files looks far slower than it is. It is written in Go because Traefik is: the two
// share the HTTP/2 server that decides what goes first when the line is full.
//
//	go run ./load/ingress 127.0.0.1:18092 http://127.0.0.1:18091
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"math/big"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: ingress <address to listen on> <the server's URL>")
	}
	target, err := url.Parse(args[1])
	if err != nil {
		return err
	}
	cert, err := certificate()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: args[0],
		Handler: &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = r.In.Host
			r.SetXForwarded()
		}},
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
	}
	return srv.ListenAndServeTLS("", "")
}

// certificate is a new one for localhost, for this run alone.
func certificate() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"localhost"}, NotBefore: now, NotAfter: now.Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}
