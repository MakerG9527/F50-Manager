package main

import (
	"context"
	"encoding/json"
	"f50/internal/storage"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T) *server {
	tmp := t.TempDir()
	m, e := storage.NewMock(tmp)
	if e != nil {
		t.Fatal(e)
	}
	return &server{driver: m, gate: make(chan struct{}, 1), tmp: tmp, mock: true, auth: auth{token: "test", expires: time.Now().Add(time.Minute)}}
}
func call(s *server, op, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/"+op, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "f50", Value: "test"})
	r.Header.Set("X-F50", "1")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

type hotplugDriver struct {
	storage.Driver
	port string
}

func (d *hotplugDriver) Probe(ctx context.Context) (storage.Device, error) {
	if d.port == "" {
		return storage.Device{}, os.ErrNotExist
	}
	dev, err := d.Driver.Probe(ctx)
	dev.Port = d.port
	return dev, err
}

func TestHotplugSameSession(t *testing.T) {
	s := fixture(t)
	d := &hotplugDriver{Driver: s.driver}
	s.driver = d
	s.readonly = true
	for _, port := range []string{"usb:003,011", "", "usb:003,013"} {
		d.port = port
		var result struct {
			Online bool
			Device storage.Device
		}
		w := call(s, "status", "")
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Online != (port != "") || result.Device.Port != port {
			t.Fatalf("unexpected status for %q: %s", port, w.Body.String())
		}
		want := 200
		if port == "" {
			want = 503
			if len(result.Device.Volumes) != 0 {
				t.Fatal("stale volume list")
			}
		} else if len(result.Device.Volumes) != 2 {
			t.Fatal("missing volumes")
		}
		if w := call(s, "list?path=/store_00010001", ""); w.Code != want {
			t.Fatalf("list for %q: %d", port, w.Code)
		}
	}
}

func TestShortCredential(t *testing.T) {
	s := fixture(t)
	file := s.tmp + "/reset.auth"
	if setup(file, strings.NewReader("abcdefgh")) == nil {
		t.Fatal("normal initialization accepted short password")
	}
	for _, pw := range []string{"七个字不够长呀", "1234567", "        ", "abcdefgh\nsecond"} {
		if createCredential(file, strings.NewReader(pw), true) == nil {
			t.Fatal("accepted invalid input")
		}
	}
	pw := "短句abc123"
	if e := createCredential(file, strings.NewReader(pw+"\r\n"), true); e != nil {
		t.Fatal(e)
	}
	s.auth.secret, _ = os.ReadFile(file)
	if call(s, "login", pw).Code != 204 {
		t.Fatal("credential does not match login")
	}
}
func TestSession(t *testing.T) {
	s := fixture(t)
	file := s.tmp + "/test.auth"
	password := "test-long-secret"
	if err := setup(file, strings.NewReader(password)); err != nil {
		t.Fatal(err)
	}
	s.auth.secret, _ = os.ReadFile(file)
	if strings.Contains(string(s.auth.secret), password) {
		t.Fatal("plaintext")
	}
	handler := http.NewCrossOriginProtection().Handler(s)
	for _, tc := range []struct {
		origin, header string
		want           int
	}{{"", "", 403}, {"https://evil.invalid", "1", 403}, {"", "1", 401}} {
		r := httptest.NewRequest("POST", "/api/status", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-F50", tc.header)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(w.Code)
		}
	}
	if call(s, "login", "wrong").Code != 401 || call(s, "login", password).Code != 429 {
		t.Fatal("throttle")
	}
	s.auth.next = time.Time{}
	w := call(s, "login", password)
	if w.Code != 204 || !w.Result().Cookies()[0].HttpOnly || call(s, "status", "").Code != 401 {
		t.Fatal("session rotation")
	}
	s.auth.token = "test"
	if call(s, "logout", "").Code != 204 || call(s, "status", "").Code != 401 {
		t.Fatal("logout")
	}
}
func TestReadOnly(t *testing.T) {
	s := fixture(t)
	s.readonly = true
	s.del = true
	for _, op := range []string{"mkdir", "upload", "delete"} {
		if call(s, op, "").Code != 403 {
			t.Fatal(op)
		}
	}
}
func TestTransfer(t *testing.T) {
	s := fixture(t)
	root := "/store_00020001"
	p := root + "/F50-Manager"
	check := func(op, body string, code int) string {
		t.Helper()
		w := call(s, op, body)
		if w.Code != code {
			t.Fatalf("%s: %d %s", op, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	check("list?path="+root+"/%2e%2e", "", 400)
	check("mkdir?path="+root+"&name=Android", "", 403)
	check("mkdir?path="+p+"&name=test", "", 204)
	suffix := "?path=" + p + "/test&name=test.txt"
	check("upload"+suffix, "abc", 204)
	check("upload"+suffix, "over", 409)
	var data struct{ Items []storage.Item }
	if e := json.Unmarshal([]byte(check("list?path="+p+"/test", "", 200)), &data); e != nil {
		t.Fatal(e)
	}
	q := suffix + "&version=" + data.Items[0].Version
	if check("download"+q, "", 200) != "abc" {
		t.Fatal("corrupt")
	}
	check("delete"+q+"&confirm=test.txt", "", 403)
	s.del = true
	check("delete"+q, "", 403)
	check("delete"+q+"&confirm=test.txt", "", 204)
	check("upload"+suffix, "changed", 204)
	check("delete"+q+"&confirm=test.txt", "", 409)
	for _, n := range []int64{12, storage.Limit + 1} {
		r := httptest.NewRequest("POST", "/api/upload?path="+p+"&name=fail.txt", strings.NewReader("x"))
		r.ContentLength = n
		r.Header.Set("X-F50", "1")
		r.AddCookie(&http.Cookie{Name: "f50", Value: "test"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code < 400 {
			t.Fatal("bad length accepted")
		}
		dirs, _ := os.ReadDir(s.tmp)
		if len(dirs) != 2 {
			t.Fatal("temp leak")
		}
	}
	b := bounded{io.Discard, 2}
	if _, err := b.Write([]byte("abc")); err == nil {
		t.Fatal("overflow")
	}
}

func TestInterruptedBodyReleasesGate(t *testing.T) {
	s := fixture(t)
	const target = "/api/upload?path=/store_00010001/F50-Manager&name=interrupted.bin"
	rd, wr := io.Pipe()
	defer rd.Close()
	defer wr.Close()
	r := httptest.NewRequest("POST", target, rd)
	r.Header.Set("X-F50", "1")
	r.AddCookie(&http.Cookie{Name: "f50", Value: "test"})
	r.ContentLength = storage.Limit
	result := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		result <- w.Code
	}()
	written := make(chan error, 1)
	go func() { _, err := wr.Write([]byte("partial")); written <- err }()
	select {
	case err := <-written:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("staging did not start")
	}
	dirs, err := os.ReadDir(s.tmp)
	if err != nil || len(dirs) != 3 {
		t.Fatal("expected a staging directory", err)
	}
	wr.CloseWithError(io.ErrUnexpectedEOF)
	select {
	case code := <-result:
		if code != 400 {
			t.Fatal(code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not return after interruption")
	}
	dirs, err = os.ReadDir(s.tmp)
	if err != nil || len(dirs) != 2 || len(s.gate) != 0 {
		t.Fatal("interrupted upload leaked resources", err)
	}
	if w := call(s, strings.TrimPrefix(target, "/api/"), "retry"); w.Code != 204 {
		t.Fatal(w.Code)
	}
}

// Simulate unsafe device conditions without filling or disconnecting a real volume.
type changedVolume struct {
	storage.Driver
	probes   int
	changeAt int
	replace  bool
}

func (d *changedVolume) Probe(ctx context.Context) (storage.Device, error) {
	device, err := d.Driver.Probe(ctx)
	d.probes++
	if d.probes >= d.changeAt {
		if d.replace {
			device.Port = "another port"
		} else {
			for i := range device.Volumes {
				device.Volumes[i].Free = 1 << 30
			}
		}
	}
	return device, err
}

func (d *changedVolume) List(ctx context.Context, path string) ([]storage.Item, error) {
	return []storage.Item{{Name: "unknown.bin", Size: -1, Version: "tag"}}, nil
}

func TestUnsafeVolume(t *testing.T) {
	const query = "?path=/store_00020001/F50-Manager&name="
	for _, tc := range []struct {
		name    string
		at      int
		replace bool
		want    int
	}{
		{"low before upload", 1, false, 409},
		{"low after staging", 2, false, 503},
		{"replacement after staging", 2, true, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			s.driver = &changedVolume{Driver: s.driver, changeAt: tc.at, replace: tc.replace}
			if w := call(s, "upload"+query+"new.bin", "sample"); w.Code != tc.want {
				t.Fatalf("upload returned %d", w.Code)
			}
			dirs, err := os.ReadDir(s.tmp)
			if err != nil || len(dirs) != 2 {
				t.Fatal("temporary workspace not cleared", err)
			}
			if w := call(s, "download"+query+"unknown.bin&version=tag", ""); w.Code != 413 {
				t.Fatalf("unknown size returned %d", w.Code)
			}
		})
	}
}

type slow struct {
	storage.Driver
	active  atomic.Int32
	overlap atomic.Bool
}

func (d *slow) Probe(ctx context.Context) (storage.Device, error) {
	if d.active.Add(1) > 1 {
		d.overlap.Store(true)
	}
	defer d.active.Add(-1)
	time.Sleep(10 * time.Millisecond)
	return d.Driver.Probe(ctx)
}
func TestSerial(t *testing.T) {
	s := fixture(t)
	d := &slow{Driver: s.driver}
	s.driver = d
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if call(s, "status", "").Code != 200 {
				t.Error("status")
			}
		})
	}
	wg.Wait()
	if d.overlap.Load() {
		t.Fatal("parallel device access")
	}
}
