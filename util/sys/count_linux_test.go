package sys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSocketCount(t *testing.T) {
	for data, want := range map[string]int{"":0,"head\n":0,"head\none\ntwo":2, "head\n"+strings.Repeat("00001: test\n",5000):5000} {
		n,err := countSockets(iotest.HalfReader(strings.NewReader(data)))
		if err!=nil || n!=want {t.Fatalf("got %d, want %d: %v",n,want,err)}
	}
	root:=t.TempDir()
	dir:=filepath.Join(root,"net")
	if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
	for _, proto:=range []string{"tcp","udp"} {
		for i, suffix:=range []string{"","6"} {
			if err:=os.WriteFile(filepath.Join(dir,proto+suffix),[]byte("header\none\ntwo\n"),0600);err!=nil{t.Fatal(err)}
			n,err:=countFamily(root,proto)
			if err!=nil || n!=2*(i+1){t.Fatalf("%s: %d, %v",proto,n,err)}
		}
	}
}

func TestDefaultRoute(t *testing.T) {
	data:="eth1 00000000 0 0003 0 0 200 00000000\nppp0 01010101 0 0001 0 0 0 FFFFFFFF\neth0 00000000 0 0003 0 0 2 00000000\n"
	if defaultRoute(strings.NewReader(data),false)!="eth0"{t.Fatal("wrong default route")}
}
func BenchmarkSocketCount(b *testing.B) {
	data := "header\n"+strings.Repeat(strings.Repeat("x",119)+"\n",50000)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i:=0;i<b.N;i++ {
		n,err:=countSockets(strings.NewReader(data))
		if err!=nil || n!=50000 { b.Fatal(n,err) }
	}
}
