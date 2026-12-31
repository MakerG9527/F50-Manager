package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Photo struct{ port string }

var unavailable = errors.New("device unavailable or ambiguous")
var malformed = errors.New("unexpected gphoto2 response")

func discover(root string) (Device, error) {
	paths, _ := filepath.Glob(root + "/*")
	var d Device
	for _, p := range paths {
		read := func(k string) string { b, _ := os.ReadFile(p + "/" + k); return strings.TrimSpace(string(b)) }
		if read("idVendor") != "19d2" || read("idProduct") != "1353" {
			continue
		}
		bus, _ := strconv.Atoi(read("busnum"))
		num, _ := strconv.Atoi(read("devnum"))
		if bus <= 0 || num <= 0 || d.Port != "" {
			return Device{}, unavailable
		}
		d.Port = fmt.Sprintf("usb:%03d,%03d", bus, num)
		d.Speed = read("speed")
	}
	if d.Port == "" {
		return d, unavailable
	}
	return d, nil
}

const sys = "/sys/bus/usb/devices"

func (g *Photo) run(ctx context.Context, w io.Writer, args ...string) error {
	d, e := discover(sys)
	if e != nil || d.Port != g.port {
		return unavailable
	}
	cmd := exec.CommandContext(ctx, "gphoto2", append([]string{"--port", g.port}, args...)...)
	// The plain C locale on OpenWrt replaces non-ASCII MTP names with '*'.
	cmd.Env = []string{"LC_ALL=C.UTF-8", "HOME=/nonexistent", "TMPDIR=/tmp", "PATH=/usr/bin:/bin:/usr/local/bin"}
	cmd.Stdout = w
	return cmd.Run()
}

type capped struct{ bytes.Buffer }

func (b *capped) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 512<<10 {
		return 0, malformed
	}
	return b.Buffer.Write(p)
}
func (g *Photo) query(ctx context.Context, a ...string) (string, error) {
	var b capped
	e := g.run(ctx, &b, a...)
	return b.String(), e
}

var rootPattern = regexp.MustCompile("^/store_[a-fA-F0-9]{8}$")

func volumes(s string) ([]Volume, error) {
	var vs []Volume
	seen := map[string]bool{}
	for _, part := range strings.Split(s, "[Storage ")[1:] {
		fields := map[string]string{}
		for _, line := range strings.Split(part, "\n") {
			k, v, ok := strings.Cut(line, "=")
			if ok {
				fields[k] = strings.TrimSpace(v)
			}
		}
		root := fields["basedir"]
		kb := func(k string) int64 {
			v, e := strconv.ParseUint(strings.TrimSuffix(fields[k], " KB"), 10, 52)
			if e != nil {
				return -1
			}
			return int64(v) * 1024
		}
		total, free := kb("totalcapacity"), kb("free")
		if seen[root] || !rootPattern.MatchString(root) || total <= 0 || free < 0 || free > total {
			return nil, malformed
		}
		seen[root] = true
		label := fields["label"]
		if label == "" {
			label = fields["description"]
		}
		if strings.Trim(label, "*? ") == "" {
			label = root
			if strings.HasPrefix(fields["type"], "3 ") {
				label = "内部共享存储"
			}
			if strings.HasPrefix(fields["type"], "4 ") {
				label = "可移动存储"
			}
		} else if strings.EqualFold(label, "TFcard") {
			label = "TF 卡"
		}
		vs = append(vs, Volume{root, label, total, free})
	}
	if len(vs) == 0 {
		return nil, malformed
	}
	return vs, nil
}
func (g *Photo) Probe(ctx context.Context) (Device, error) {
	d, e := discover(sys)
	if e != nil {
		return d, e
	}
	g.port = d.Port
	s, e := g.query(ctx, "--storage-info")
	if e != nil {
		return d, e
	}
	d.Volumes, e = volumes(s)
	return d, e
}

var fileLine = regexp.MustCompile("^FILENAME='(.*)'( .*)?$")
// gPhoto2 2.5.28 pads small sizes with spaces.
var fileSize = regexp.MustCompile(" FILESIZE= *([0-9]+)( |$)")

func parseList(p, folders, files string) ([]Item, error) {
	items := []Item{}
	for i, data := range []string{folders, files} {
		for _, line := range strings.Split(strings.TrimSuffix(data, "\n"), "\n") {
			if line == "" {
				continue
			}
			full := line
			size := int64(-1)
			if i == 1 {
				match := fileLine.FindStringSubmatch(line)
				if match == nil {
					return nil, malformed
				}
				full = match[1]
				if m := fileSize.FindStringSubmatch(match[2]); m != nil {
					var e error
					size, e = strconv.ParseInt(m[1], 10, 64)
					if e != nil {
						return nil, malformed
					}
				}
			}
			n, ok := strings.CutPrefix(full, p+"/")
			if !ok || strings.Contains(n, "/") {
				return nil, malformed
			}
			if Valid(n) {
				items = append(items, Item{n, i == 0, size, version(line)})
			}
			if len(items) > 3000 {
				return nil, malformed
			}
		}
	}
	return items, nil
}
func (g *Photo) List(ctx context.Context, p string) ([]Item, error) {
	a, e := g.query(ctx, "--folder", p, "--no-recurse", "--quiet", "--list-folders")
	if e != nil {
		return nil, e
	}
	b, e := g.query(ctx, "--folder", p, "--no-recurse", "--parsable", "--list-files")
	if e != nil {
		return nil, e
	}
	items, err := parseList(p, a, b)
	for i := range items {
		items[i].Version = version(g.port + ":" + items[i].Version)
	}
	return items, err
}
func (g *Photo) Upload(ctx context.Context, p, file string) error {
	return g.run(ctx, io.Discard, "--folder", p, "--upload-file", file)
}
func (g *Photo) Mkdir(ctx context.Context, p, n string) error {
	return g.run(ctx, io.Discard, "--folder", p, "--mkdir", n)
}
func (g *Photo) Download(ctx context.Context, p, n string, w io.Writer) error {
	if !strings.Contains(n, ".") {
		return malformed
	}
	return g.run(ctx, w, "--folder", p, "--no-recurse", "--stdout", "--get-file", n)
}
func (g *Photo) Delete(ctx context.Context, p, n string) error {
	if !strings.Contains(n, ".") {
		return malformed
	}
	return g.run(ctx, io.Discard, "--folder", p, "--no-recurse", "--delete-file", n)
}
