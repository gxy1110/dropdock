package netutil

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// NewHTTPClient creates an HTTP client configured with optional HTTP/SOCKS5 proxy,
// TLS verification option, and disabled transparent decompression so byte ranges stay exact.
func NewHTTPClient(proxyRaw string, insecureTLS bool, timeout time.Duration) (*http.Client, error) {
	dialer := &net.Dialer{
		Timeout:   25 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   20 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
		ResponseHeaderTimeout: 35 * time.Second,
		DisableCompression:    true,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: insecureTLS, //nolint:gosec // user-controlled per-task option
		},
	}

	proxyRaw = strings.TrimSpace(proxyRaw)
	if proxyRaw != "" {
		pu, err := url.Parse(proxyRaw)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy url: %w", err)
		}
		switch strings.ToLower(pu.Scheme) {
		case "http", "https":
			tr.Proxy = http.ProxyURL(pu)
		case "socks5", "socks5h":
			var auth *proxy.Auth
			if pu.User != nil {
				pw, _ := pu.User.Password()
				auth = &proxy.Auth{
					User:     pu.User.Username(),
					Password: pw,
				}
			}
			socksDialer, err := proxy.SOCKS5("tcp", pu.Host, auth, dialer)
			if err != nil {
				return nil, fmt.Errorf("failed to configure socks5 proxy: %w", err)
			}
			if cd, ok := socksDialer.(proxy.ContextDialer); ok {
				tr.DialContext = cd.DialContext
			} else {
				tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					return socksDialer.Dial(network, addr)
				}
			}
			tr.Proxy = nil
		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %s", pu.Scheme)
		}
	}

	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 12 {
				return fmt.Errorf("stopped after 12 redirects")
			}
			// Preserve custom headers across redirects (Referer, User-Agent, etc.)
			if len(via) > 0 {
				prev := via[len(via)-1]
				for k, vals := range prev.Header {
					lk := strings.ToLower(k)
					if lk == "authorization" || lk == "cookie" {
						// Only carry cookies/auth to same host
						if req.URL.Host != prev.URL.Host {
							continue
						}
					}
					if _, exists := req.Header[k]; !exists {
						req.Header[k] = append([]string(nil), vals...)
					}
				}
			}
			return nil
		},
	}, nil
}

// ApplyHeaders sets default User-Agent and user-provided custom headers onto an HTTP request.
func ApplyHeaders(req *http.Request, headers map[string]string, defaultUA string) {
	hasUA := false
	for k, v := range headers {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		lk := strings.ToLower(k)
		if lk == "host" || lk == "content-length" || lk == "accept-encoding" {
			continue
		}
		if lk == "user-agent" {
			hasUA = true
		}
		req.Header.Set(k, v)
	}
	if !hasUA && defaultUA != "" {
		req.Header.Set("User-Agent", defaultUA)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "*/*")
	}
}
