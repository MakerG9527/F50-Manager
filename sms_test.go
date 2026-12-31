package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestSMSProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "sid=fake" || r.Header.Get("Authorization") != "" {
			t.Error("credential isolation")
		}
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "rotated"})
		w.Write([]byte("<head></head><body>demo</body>"))
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	h := smsHandler(target, http.DefaultTransport, "192.168.1.1:8091", netip.MustParsePrefix("192.168.1.0/24"))
	for _, tc := range []struct {
		path, remote, ref string
		code              int
	}{
		{"/index.html", "192.168.1.2", "", 200}, {"/index.html", "10.0.1.2", "", 403}, {"/goform/demo", "192.168.1.2", "http://bad.invalid/", 403}, {"/goform/demo", "192.168.1.2", "http://192.168.1.1:8091/index.html", 200},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Host = "192.168.1.1:8091"
		r.RemoteAddr = tc.remote + ":54321"
		r.Header.Set("Cookie", "Admin-Token=test; f50=demo; zte_sms_sid=fake")
		r.Header.Set("Authorization", "dummy")
		r.Header.Set("Referer", tc.ref)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(w.Code)
		}
		if w.Code == 200 {
			if !strings.HasPrefix(w.Header().Get("Set-Cookie"), "zte_sms_sid=") {
				t.Fatal("cookie namespace")
			}
			if strings.Contains(w.Body.String(), "#smslist") != (tc.path == "/index.html") {
				t.Fatal("unexpected injection")
			}
		}
	}
}
