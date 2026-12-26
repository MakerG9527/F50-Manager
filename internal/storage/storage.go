package storage

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Limit = 16 << 20
const Workspace = "F50-Manager"

type Volume struct {
	Root, Label string
	Total, Free int64
}
type Item struct {
	Name    string
	Dir     bool
	Size    int64
	Version string
}
type Device struct {
	Port, Speed string
	Volumes     []Volume
}

type Driver interface {
	Probe(context.Context) (Device, error)
	List(context.Context, string) ([]Item, error)
	Upload(context.Context, string, string) error
	Download(context.Context, string, string, io.Writer) error
	Mkdir(context.Context, string, string) error
	Delete(context.Context, string, string) error
}

func Valid(s string) bool {
	return len(s) > 0 && len(s) <= 160 && utf8.ValidString(s) && !strings.ContainsAny(s, "/\\:*?\"<>|") && !strings.HasPrefix(s, ".") && !strings.HasPrefix(s, "-") && !strings.HasSuffix(s, ".") && strings.TrimSpace(s) == s && filepath.IsLocal(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}
func Resolve(d Device, p string) (Volume, bool) {
	parts := strings.Split(p, "/")
	if len(parts) < 2 || len(parts) > 20 || parts[0] != "" {
		return Volume{}, false
	}
	for _, s := range parts[1:] {
		if !Valid(s) {
			return Volume{}, false
		}
	}
	for _, v := range d.Volumes {
		if "/"+parts[1] == v.Root {
			return v, true
		}
	}
	return Volume{}, false
}
func Writable(v Volume, p string) bool {
	base := v.Root + "/" + Workspace
	return p == base || strings.HasPrefix(p, base+"/")
}
func version(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

type Mock struct{ base string }

func NewMock(base string) (*Mock, error) {
	m := &Mock{base}
	for _, v := range mockVolumes() {
		dir := base + v.Root + "/" + Workspace
		if err := os.MkdirAll(dir+"/旅行照片", 0700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dir+"/使用说明.txt", []byte("欢迎使用 F50 Manager。Mock 数据仅在本次运行中保留。"), 0600); err != nil {
			return nil, err
		}
	}
	return m, nil
}
func mockVolumes() []Volume {
	return []Volume{{"/store_00010001", "内部共享存储", 24985972244, 16750372454}, {"/store_00020001", "闪迪 TF 卡", 63533344325, 39621073305}}
}
func (m *Mock) Probe(ctx context.Context) (Device, error) {
	vs := mockVolumes()
	for i, v := range vs {
		err := filepath.Walk(m.base+v.Root, func(_ string, f os.FileInfo, e error) error {
			if e != nil {
				return e
			}
			if !f.IsDir() {
				vs[i].Free -= f.Size()
			}
			return ctx.Err()
		})
		if err != nil {
			return Device{}, err
		}
	}
	return Device{"Mock", "5000", vs}, nil
}
func (m *Mock) List(ctx context.Context, p string) ([]Item, error) {
	entries, e := os.ReadDir(m.base + p)
	out := []Item{}
	for _, entry := range entries {
		f, err := entry.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, Item{f.Name(), f.IsDir(), f.Size(), version(fmt.Sprint(p, f.Name(), f.Size(), f.ModTime()))})
	}
	return out, e
}
func (m *Mock) Upload(ctx context.Context, p, file string) error {
	return os.Rename(file, m.base+p+"/"+filepath.Base(file))
}
func (m *Mock) Download(ctx context.Context, p, n string, w io.Writer) error {
	f, e := os.Open(m.base + p + "/" + n)
	if e != nil {
		return e
	}
	defer f.Close()
	_, e = io.Copy(w, f)
	return e
}
func (m *Mock) Mkdir(ctx context.Context, p, n string) error  { return os.Mkdir(m.base+p+"/"+n, 0700) }
func (m *Mock) Delete(ctx context.Context, p, n string) error { return os.Remove(m.base + p + "/" + n) }
