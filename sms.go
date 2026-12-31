package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed deploy/gl-menu/return.js
var smsReturn []byte

// The browser loads the unmodified vendor app after installing our one-shot navigation listener.
func modifySMSResponse(res *http.Response) error {
	h := res.Header
	cookies := res.Cookies()
	h.Del("Set-Cookie")
	for _, c := range cookies {
		c.Name = "zte_sms_" + c.Name
		c.Domain = ""
		c.HttpOnly = true
		h.Add("Set-Cookie", c.String())
	}
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	if res.Request.URL.Path != "/index.html" || res.StatusCode != 200 {
		return nil
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 128<<10))
	if err != nil || len(b) >= 128<<10 || !bytes.Contains(b, []byte("</head>")) {
		return errors.New("unexpected F50 index")
	}
	b = bytes.Replace(b, []byte("</head>"), []byte("<script>"+string(smsReturn)+"</script></head>"), 1)
	res.Body = io.NopCloser(bytes.NewReader(b))
	res.ContentLength = int64(len(b))
	h.Set("Content-Length", strconv.Itoa(len(b)))
	h.Del("ETag")
	h.Del("Last-Modified")
	return nil
}

func smsHandler(target *url.URL, transport http.RoundTripper, address string, src netip.Prefix) http.Handler {
	origin := "http://" + address
	proxy := httputil.ReverseProxy{Transport: transport, ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, _ error) {
			http.Error(w, "F50 暂不可用，请检查 USB 连接或使用原生后台。", 502)
		},
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			h := make(http.Header)
			for _, k := range []string{"Accept", "Content-Type", "User-Agent", "Accept-Language", "X-Requested-With"} {
				if v := p.In.Header.Get(k); v != "" {
					h.Set(k, v)
				}
			}
			h.Set("Referer", target.String()+"/index.html")
			if p.In.Method == "POST" {
				h.Set("Origin", target.String())
			}
			p.Out.Header = h
			for _, c := range p.In.Cookies() {
				if name, ok := strings.CutPrefix(c.Name, "zte_sms_"); ok && name != "" {
					c.Name = name
					p.Out.AddCookie(c)
				}
			}
		}, ModifyResponse: modifySMSResponse}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remote, e := netip.ParseAddrPort(r.RemoteAddr)
		path := r.URL.Path
		entry := path == "/index.html" && r.Method == "GET"
		if e != nil || !src.Contains(remote.Addr()) || r.Host != address || r.URL.IsAbs() ||
			(r.Method != "GET" && r.Method != "POST") || r.Header.Get("Upgrade") != "" ||
			(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) ||
			(!entry && !strings.HasPrefix(r.Referer(), origin+"/") && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
			http.Error(w, "Forbidden", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		proxy.ServeHTTP(w, r)
	})
}

// Lines: upstream IPv4@interface, then one IP:8091@interface source-prefix per line.
func startSMS(ctx context.Context, file string, allowed []endpoint) map[string][]netip.Prefix {
	enabled := map[string][]netip.Prefix{}
	if file == "" {
		return enabled
	}
	data, err := os.ReadFile(file)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	host, dev, _ := strings.Cut(strings.TrimSpace(lines[0]), "@")
	ip, e := netip.ParseAddr(host)
	var lc net.ListenConfig
	if err != nil || e != nil || !ip.Is4() || !ip.IsPrivate() || dev == "" || bindInterface(&lc, dev) != nil {
		log.Print("invalid SMS uplink")
		return enabled
	}
	dial := net.Dialer{Control: lc.Control, Timeout: 5 * time.Second}
	transport := &http.Transport{DialContext: dial.DialContext, MaxConnsPerHost: 12, IdleConnTimeout: 20 * time.Second, ResponseHeaderTimeout: 20 * time.Second}
	target := &url.URL{Scheme: "http", Host: host}
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		prefix, e := netip.ParsePrefix(fields[1])
		if e != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() < 24 {
			continue
		}
		for _, ep := range allowed {
			local, _, _ := net.SplitHostPort(ep.address)
			ep.address = local + ":8091"
			if fields[0] != ep.address+"@"+ep.device || ep.device == "" {
				continue
			}
			enabled[local] = append(enabled[local], prefix)
			srv := &http.Server{Handler: smsHandler(target, transport, ep.address, prefix), ReadTimeout: 30 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
			go serveExtra(ctx, srv, ep)
			go func() { <-ctx.Done(); srv.Close() }()
		}
	}
	return enabled
}

func (s *server) smsAvailable(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.Host)
	remote, e := netip.ParseAddrPort(r.RemoteAddr)
	if e == nil {
		for _, p := range s.sms[host] {
			if p.Contains(remote.Addr()) {
				return true
			}
		}
	}
	return false
}
