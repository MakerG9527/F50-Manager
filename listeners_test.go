package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEndpoints(t *testing.T) {
	const primary = "127.0.0.1:8090"
	got, err := endpoints(primary, "192.168.50.1:8090@br-lan,10.88.0.2:8090@wg0,10.88.0.2:8090@br-lan")
	if err != nil || len(got) != 4 || got[3].device != "br-lan" || got[1].device != "br-lan" || got[2].device != "wg0" {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"0.0.0.0:8090@wan", "[::]:8090@wg0", "8.8.8.8:8090@wan", "localhost:8090", "10.1.1.1:0@wg0", "10.1.1.1:8090", "10.1.1.1:8090@", "10.1.1.1:8090@a,10.1.1.1:8090@a", "10.1.1.1:8090@a/b", primary + "@lo"} {
		if _, err := endpoints(primary, bad); err == nil {
			t.Error(bad)
		}
	}
}
func TestNativeHost(t *testing.T) {
	s := fixture(t)
	s.nativeHost = "10.88.0.2"
	for addr, want := range map[string]string{"127.0.0.1": "", "192.168.50.1": s.nativeHost, "10.88.0.2": s.nativeHost} {
		r := httptest.NewRequest("POST", "/api/status", nil)
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(addr)}))
		r.AddCookie(&http.Cookie{Name: "f50", Value: "test"})
		r.Header.Set("X-F50", "1")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var body struct{ NativeHost string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.NativeHost != want {
			t.Fatal(addr, w.Body.String())
		}
	}
}
func TestUnavailableExtraStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); serveExtra(ctx, &http.Server{}, endpoint{"10.1.1.1:8090", "f50-missing"}) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("retry did not stop")
	}
}
