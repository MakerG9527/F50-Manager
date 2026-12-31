package main

import (
	"context"
	"encoding/json"
	"errors"
	"f50/internal/storage"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type server struct {
	sms        map[string][]netip.Prefix
	nativeHost string
	auth       auth
	driver     storage.Driver
	tmp        string
	mock, del  bool
	readonly   bool
	gate       chan struct{}
}

var start = time.Now()

func metrics() map[string]any {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	out := map[string]any{"platform": runtime.GOOS + " / " + runtime.GOARCH, "uptime": int(time.Since(start).Seconds()), "heap": m.HeapAlloc, "cores": runtime.NumCPU()}
	for _, path := range []string{"/proc/meminfo", "/proc/self/status", "/proc/loadavg"} {
		b, e := os.ReadFile(path)
		if e != nil {
			continue
		}
		if strings.HasSuffix(path, "loadavg") {
			out["load"] = strings.Fields(string(b))[0]
			continue
		}
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) < 2 {
				continue
			}
			switch f[0] {
			case "MemTotal:", "MemAvailable:", "VmRSS:":
				v, _ := strconv.Atoi(f[1])
				out[strings.TrimSuffix(f[0], ":")] = v * 1024
			}
		}
	}
	return out
}
func reply(w http.ResponseWriter, x any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(x)
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.auth.allow(w, r) {
		return
	}
	op := strings.TrimPrefix(r.URL.Path, "/api/")
	if op == "metrics" {
		reply(w, metrics())
		return
	}
	switch op {
	case "status", "list", "download":
	case "upload", "mkdir", "delete":
		if s.readonly {
			http.Error(w, "当前为只读模式", 403)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	timeout := 25 * time.Second
	if op == "download" || op == "upload" {
		timeout = 150 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		http.Error(w, "设备忙，等待超时", 503)
		return
	}
	d, e := s.driver.Probe(ctx)
	if op == "status" {
		native := ""
		if local, ok := ctx.Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && !local.IP.IsLoopback() {
			native = s.nativeHost
		}
		reply(w, map[string]any{"online": e == nil, "device": d, "mock": s.mock, "readonly": s.readonly, "deletion": s.del, "limit": storage.Limit, "metrics": metrics(), "nativeHost": native, "smsEntry": s.smsAvailable(r)})
		return
	}
	fail := func() { http.Error(w, "设备不可用或操作失败，请刷新目录核实结果", 503) }
	if e != nil {
		fail()
		return
	}
	q := r.URL.Query()
	p, n := q.Get("path"), q.Get("name")
	v, ok := storage.Resolve(d, p)
	if !ok || op != "list" && !storage.Valid(n) {
		http.Error(w, "路径或名称无效", 400)
		return
	}
	writable := !s.readonly && storage.Writable(v, p)
	items, e := s.driver.List(ctx, p)
	if e != nil {
		fail()
		return
	}
	if op == "list" {
		reply(w, map[string]any{"items": items, "writable": writable})
		return
	}
	var target storage.Item
	matches := 0
	for _, f := range items {
		if strings.EqualFold(f.Name, n) {
			matches++
			target = f
		}
	}
	switch op {
	case "mkdir", "upload":
		if !writable && !(op == "mkdir" && p == v.Root && n == storage.Workspace) {
			http.Error(w, "仅可写入 F50-Manager 目录", 403)
			return
		}
		if matches != 0 {
			http.Error(w, "名称已存在", 409)
			return
		}
		if v.Free < 1<<30+storage.Limit {
			http.Error(w, "需保留 1 GiB 安全空间", 409)
			return
		}
		if op == "mkdir" {
			e = s.driver.Mkdir(ctx, p, n)
			break
		}
		if r.ContentLength <= 0 || r.ContentLength > storage.Limit || !strings.Contains(n, ".") {
			http.Error(w, "仅接受带扩展名的非空文件，最大 16 MiB", 413)
			return
		}
		if !s.mock && !scratchOK(s.tmp) || s.mock && mockFull(s.tmp) {
			http.Error(w, "临时空间不足或 /tmp 不是 tmpfs", 507)
			return
		}
		dir, err := os.MkdirTemp(s.tmp, "f50-upload-")
		if err != nil {
			fail()
			return
		}
		defer os.RemoveAll(dir)
		file := filepath.Join(dir, n)
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			fail()
			return
		}
		controller := http.NewResponseController(w)
		controller.SetReadDeadline(time.Now().Add(90 * time.Second))
		stopRead := context.AfterFunc(ctx, func() { controller.SetReadDeadline(time.Now()) })
		count, err := io.Copy(f, http.MaxBytesReader(w, r.Body, storage.Limit))
		stopRead()
		if f.Close() != nil || err != nil || count != r.ContentLength || ctx.Err() != nil {
			http.Error(w, "上传中断", 400)
			return
		}
		// Recheck the same device, capacity and collision after receiving a slow upload.
		current, err := s.driver.Probe(ctx)
		vol, found := storage.Resolve(current, p)
		if err != nil || !found || current.Port != d.Port || vol.Total != v.Total || vol.Free < 1<<30+count {
			fail()
			return
		}
		fresh, err := s.driver.List(ctx, p)
		if err != nil {
			fail()
			return
		}
		for _, item := range fresh {
			if strings.EqualFold(item.Name, n) {
				http.Error(w, "名称已存在", 409)
				return
			}
		}
		e = s.driver.Upload(ctx, p, file)
	case "download", "delete":
		if matches != 1 || target.Dir || target.Name != n || target.Version != q.Get("version") || !strings.Contains(n, ".") {
			http.Error(w, "文件已变化或无法唯一识别", 409)
			return
		}
		if op == "delete" {
			if !s.del || !writable || q.Get("confirm") != n || target.Size < 0 {
				http.Error(w, "删除未启用或确认不匹配", 403)
				return
			}
			e = s.driver.Delete(ctx, p, n)
			break
		}
		if target.Size < 0 || target.Size > storage.Limit {
			http.Error(w, "大小未知或超过传输限制", 413)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(target.Size, 10))
		stream := &bounded{w, target.Size}
		if err := s.driver.Download(ctx, p, n, stream); err != nil || stream.left != 0 {
			panic(http.ErrAbortHandler)
		}
		return
	}
	if e != nil {
		fail()
		return
	}
	w.WriteHeader(204)
}

type bounded struct {
	w    io.Writer
	left int64
}

func (b *bounded) Write(p []byte) (int, error) {
	if int64(len(p)) > b.left {
		return 0, errors.New("size changed")
	}
	n, e := b.w.Write(p)
	b.left -= int64(n)
	return n, e
}
func mockFull(dir string) bool {
	var total int64
	filepath.Walk(dir, func(_ string, f os.FileInfo, e error) error {
		if e == nil && !f.IsDir() {
			total += f.Size()
		}
		return nil
	})
	return total >= 64<<20
}
