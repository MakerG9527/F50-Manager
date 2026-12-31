package storage

import (
	"os"
	"testing"
)

func TestDiscovery(t *testing.T) {
	root := t.TempDir()
	if _, e := discover(root); e == nil {
		t.Fatal("expected offline")
	}
	for _, n := range []string{"7", "12"} {
		dir := root + "/2-3"
		os.MkdirAll(dir, 0700)
		for k, v := range map[string]string{"busnum": "3", "devnum": n, "idVendor": "19d2", "idProduct": "1353", "speed": "5000"} {
			if e := os.WriteFile(dir+"/"+k, []byte(v+"\n"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		d, e := discover(root)
		if e != nil || d.Port != map[string]string{"7": "usb:003,007", "12": "usb:003,012"}[n] {
			t.Fatal(d, e)
		}
	}
}
func TestPhotoPaddedSize(t *testing.T) {
	const line = "FILENAME='/store_00010001/sample.bin' PERMS=rd FILESIZE="
	for raw, want := range map[string]int64{" 4096": 4096, "    0": 0, " 123KB": -1, " -1": -1, " ": -1} {
		got, err := parseList("/store_00010001", "", line+raw+" FILETYPE=application/x-unknown FILEMTIME=123\n")
		if err != nil || len(got) != 1 || got[0].Size != want {
			t.Fatalf("%q: %v %v", raw, got, err)
		}
	}
	if _, err := parseList("/store_00010001", "", line+" 99999999999999999999"); err == nil {
		t.Fatal("accepted overflowing size")
	}
	v, err := volumes("[Storage 0]\ndescription=????????\nbasedir=/store_00010001\ntype=3 Fixed RAM\ntotalcapacity=100 KB\nfree=1 KB")
	if err != nil || len(v) != 1 || v[0].Label != "内部共享存储" {
		t.Fatal(v, err)
	}
}

func TestParse(t *testing.T) {
	unicodeItems, unicodeErr := parseList("/store_00010001/资料", "", "FILENAME='/store_00010001/资料/恢复 check.bin' PERMS=rd FILESIZE=65536 FILETYPE=application/octet-stream FILEMTIME=123\n")
	if unicodeErr != nil || len(unicodeItems) != 1 || unicodeItems[0].Name != "恢复 check.bin" || unicodeItems[0].Size != 65536 {
		t.Fatal(unicodeItems, unicodeErr)
	}
	actual, err := volumes("[Storage 0]\ndescription=********\nbasedir=/store_00010001\ntype=3 Fixed RAM\ntotalcapacity=24397824 KB\nfree=22828636 KB")
	if err != nil || actual[0].Label != "内部共享存储" {
		t.Fatal(actual, err)
	}
	v, e := volumes("[Storage 0]\nbasedir=/store_abc12345\ntotalcapacity=1000 KB\nfree=0 KB\n[Storage 1]\nbasedir=/store_12345678\ntotalcapacity=100 KB\nfree=23 KB")
	if e != nil || len(v) != 2 || v[1].Free != 23552 {
		t.Fatal(v, e)
	}
	if _, e := volumes("[Storage 0]\nbasedir=/store_12345678\ntotalcapacity=100 KB"); e == nil {
		t.Fatal("missing free space")
	}
	p := v[0].Root
	items, e := parseList(p, p+"/文档\n", "FILENAME='"+p+"/it's a.txt' PERMS=rd FILESIZE=321 FILEMTIME=77\n")
	if e != nil || len(items) != 2 || items[1].Size != 321 || items[1].Name != "it's a.txt" || !items[0].Dir {
		t.Fatal(items, e)
	}
	if _, e = parseList(p, "", "unexpected"); e == nil {
		t.Fatal("invalid listing")
	}
	for _, bad := range []string{"../x", "..", "a/b", "--reset", "a\\b", "x:stream", "bad\nname", ".hidden", " "} {
		if Valid(bad) {
			t.Fatal(bad)
		}
	}
}
