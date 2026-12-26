package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type auth struct {
	secret        []byte
	mu            sync.Mutex
	token         string
	expires, next time.Time
}

func derive(s string, salt []byte) []byte {
	key, e := pbkdf2.Key(sha256.New, s, salt, 600000, 32)
	if e != nil {
		panic(e)
	}
	return key
}
func setup(path string, r io.Reader) error {
	return createCredential(path, r, false)
}
func createCredential(path string, r io.Reader, allowShort bool) error {
	data, e := io.ReadAll(io.LimitReader(r, 515))
	s := strings.TrimRight(string(data), "\r\n")
	if e != nil || len(data) >= 515 || !utf8.ValidString(s) || len(s) > 512 || strings.ContainsAny(s, "\r\n") || strings.TrimSpace(s) == "" {
		return errors.New("请输入非空单行密码，最长 512 字节")
	}
	if allowShort {
		if utf8.RuneCountInString(s) < 8 {
			return errors.New("请至少输入 8 个字符")
		}
	} else if len(s) < 12 {
		return errors.New("请至少输入 12 字节")
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(append(salt, derive(s, salt)...))
	if e != nil {
		f.Close()
		return e
	}
	return f.Close()
}
func (a *auth) allow(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "POST" || r.Header.Get("X-F50") != "1" {
		http.Error(w, "请求被拒绝", 403)
		return false
	}
	if r.URL.Path == "/api/login" {
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 512))
		if e != nil {
			http.Error(w, "密码过长", 400)
			return false
		}
		if !a.mu.TryLock() {
			http.Error(w, "请稍后重试", 429)
			return false
		}
		defer a.mu.Unlock()
		if time.Now().Before(a.next) {
			http.Error(w, "请稍后重试", 429)
			return false
		}
		if subtle.ConstantTimeCompare(derive(string(b), a.secret[:16]), a.secret[16:]) != 1 {
			a.next = time.Now().Add(2 * time.Second)
			http.Error(w, "密码错误", 401)
			return false
		}
		buf := make([]byte, 32)
		rand.Read(buf)
		a.token = hex.EncodeToString(buf)
		a.expires = time.Now().Add(8 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: "f50", Value: a.token, Path: "/api/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		w.WriteHeader(204)
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c, e := r.Cookie("f50")
	if e != nil || a.token == "" || time.Now().After(a.expires) || subtle.ConstantTimeCompare([]byte(a.token), []byte(c.Value)) != 1 {
		http.Error(w, "请重新登录", 401)
		return false
	}
	if r.URL.Path == "/api/logout" {
		a.token = ""
		http.SetCookie(w, &http.Cookie{Name: "f50", Path: "/api/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		w.WriteHeader(204)
		return false
	}
	return true
}
