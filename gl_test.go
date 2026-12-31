package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGL(t *testing.T) {
	sid := strings.Repeat("a", 32)
	data := []byte(`{"sessions":{"` + sid + `":{"username":"root","aclgroup":"root"}}}`)
	for _, bad := range []string{"{}", "!", strings.Replace(string(data), "root", "guest", 1), strings.ReplaceAll(string(data), "group\":\"root", "group\":\"guest")} {
		if glAdmin([]byte(bad), sid) {
			t.Fatal("invalid admin accepted")
		}
	}
	a := auth{verifyGL: func(r *http.Request, s string) bool { return glAdmin(data, s) }}
	login := func(method, origin, value string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.11.1:8090/gl-login", nil)
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.11.1"), Port: 8090}))
		r.Header.Set("Origin", origin)
		r.AddCookie(&http.Cookie{Name: "Admin-Token", Value: value})
		w := httptest.NewRecorder()
		a.glLogin(w, r)
		return w
	}
	origin := "http://192.168.11.1"
	for _, w := range []*httptest.ResponseRecorder{login("GET", origin, sid), login("POST", origin+":8088", sid), login("POST", "", sid), login("POST", origin, ""), login("POST", origin, strings.Repeat("b", 32))} {
		if w.Header().Get("Set-Cookie") != "" {
			t.Fatal("bad login")
		}
	}
	w := login("POST", origin, sid)
	if w.Code != 303 || w.Header().Get("Location") != "/#files" {
		t.Fatal(w.Code)
	}
	check := func(s string) bool {
		r := httptest.NewRequest("POST", "/api/status", nil)
		r.Header.Set("X-F50", "1")
		r.AddCookie(w.Result().Cookies()[0])
		r.AddCookie(&http.Cookie{Name: "Admin-Token", Value: s})
		return a.allow(httptest.NewRecorder(), r)
	}
	if !check(sid) || check("") || check(strings.Repeat("b", 32)) {
		t.Fatal("binding")
	}
	data = nil
	if check(sid) {
		t.Fatal("expired session accepted")
	}
}
