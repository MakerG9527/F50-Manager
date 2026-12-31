package main

import (
	"context"
	"embed"
	"f50/internal/storage"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web/dist
var assets embed.FS

func main() {
	addr := flag.String("listen", "127.0.0.1:8090", "loopback or private IP:port")
	extra := flag.String("extra-listen", os.Getenv("F50_EXTRA_LISTEN"), "Linux: comma-separated IP:port@interface entries")
	native := flag.String("native-host", os.Getenv("F50_NATIVE_HOST"), "private IPv4 for direct clients' native F50 links")
	mock := flag.Bool("mock", false, "temporary demo storage")
	del := flag.Bool("delete", false, "enable confirmed workspace file removal")
	ro := flag.Bool("readonly", false, "reject all storage mutations")
	path := flag.String("auth", "manager.auth", "credential file")
	initPW := flag.Bool("init", false, "create credentials from stdin")
	shortPW := flag.Bool("init-short", false, "explicitly create a credential from 8+ characters on stdin")
	gl := flag.Bool("gl-sso", false, "enable local GL.iNet admin sign-in")
	smsConfig := flag.String("sms-config", "", "optional SMS proxy config")
	flag.Parse()
	if *initPW || *shortPW {
		if e := createCredential(*path, os.Stdin, *shortPW); e != nil {
			log.Fatal(e)
		}
		return
	}
	listeners, e := endpoints(*addr, *extra)
	if e != nil {
		log.Fatal(e)
	}
	if ip := net.ParseIP(*native); *native != "" && (ip.To4() == nil || !ip.IsPrivate() || ip.String() != *native) {
		log.Fatal("native-host must be a private IPv4 address")
	}
	key, e := os.ReadFile(*path)
	if e != nil || len(key) != 48 {
		log.Fatal("请先使用 -init 初始化密码文件")
	}
	var driver storage.Driver = &storage.Photo{}
	tmp := "/tmp"
	if *mock {
		tmp, e = os.MkdirTemp("", "f50-demo-")
		if e != nil {
			log.Fatal(e)
		}
		defer os.RemoveAll(tmp)
		driver, e = storage.NewMock(tmp)
		if e != nil {
			log.Fatal(e)
		}
	}
	api := &server{auth: auth{secret: key}, driver: driver, tmp: tmp, mock: *mock, del: *del && !*ro, readonly: *ro, gate: make(chan struct{}, 1)}
	api.nativeHost = *native
	dist, _ := fs.Sub(assets, "web/dist")
	mux := http.NewServeMux()
	if *gl {
		api.auth.verifyGL = checkGL
		mux.HandleFunc("/gl-login", api.auth.glLogin)
	}
	mux.Handle("/", http.FileServerFS(dist))
	mux.Handle("/api/", http.NewCrossOriginProtection().Handler(api))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	api.sms = startSMS(ctx, *smsConfig, listeners[1:])
	srv := http.Server{Addr: *addr, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 3 * time.Minute, WriteTimeout: 4 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384, BaseContext: func(net.Listener) context.Context { return ctx }, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})}
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		srv.Shutdown(timeout)
		close(done)
	}()
	for _, ep := range listeners[1:] {
		go serveExtra(ctx, &srv, ep)
	}
	if e := serveEndpoint(ctx, &srv, listeners[0]); e != http.ErrServerClosed {
		log.Fatal(e)
	}
	<-done
}
