package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os/exec"
	"time"
)

// Caller holds a.mu. A zero binding denotes a password session.
func (a *auth) issue(w http.ResponseWriter, r *http.Request, binding [32]byte) {
	buf := make([]byte, 32)
	rand.Read(buf)
	a.token = hex.EncodeToString(buf)
	a.binding = binding
	a.expires = time.Now().Add(8 * time.Hour)
	http.SetCookie(w, &http.Cookie{Name: "f50", Value: a.token, Path: "/api/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}

func glCookie(r *http.Request) string {
	cookies := r.CookiesNamed("Admin-Token")
	if len(cookies) != 1 || len(cookies[0].Value) != 32 {
		return ""
	}
	return cookies[0].Value
}

func glAdmin(data []byte, sid string) bool {
	var status struct {
		Sessions map[string]struct{ Username, ACLGroup string }
	}
	if json.Unmarshal(data, &status) != nil {
		return false
	}
	s := status.Sessions[sid]
	return s.Username == "root" && s.ACLGroup == "root"
}

// Read the session table without extending lifetimes or putting credentials in argv.
func checkGL(r *http.Request, sid string) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/bin/ubus", "-S", "call", "gl-session", "status").Output()
	return err == nil && glAdmin(data, sid)
}

func (a *auth) glLogin(w http.ResponseWriter, r *http.Request) {
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || !local.IP.IsPrivate() || local.IP.To4() == nil || r.Host != local.String() || r.Method != "POST" || r.Header.Get("Origin") != "http://"+local.IP.String() {
		http.Error(w, "请求被拒绝", 403)
		return
	}
	sid := glCookie(r)
	if sid == "" || !a.mu.TryLock() {
		http.Redirect(w, r, "/#gl-expired", 303)
		return
	}
	defer a.mu.Unlock()
	if a.verifyGL == nil || !a.verifyGL(r, sid) {
		http.Redirect(w, r, "/#gl-expired", 303)
		return
	}
	a.issue(w, r, sha256.Sum256([]byte(sid)))
	http.Redirect(w, r, "/#files", 303)
}
