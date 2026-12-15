package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A Windows program built with the resources has them where Windows looks:
// the icon's pictures, the icon (ID 1) and the version.
func TestLinkedIn(t *testing.T) {
	ico, err := os.ReadFile("../../assets/dot.ico")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := resources(ico, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.26\n"), 0o644)
		os.WriteFile(filepath.Join(dir, "x.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
		os.WriteFile(filepath.Join(dir, "rsrc_windows_"+arch+".syso"), object(arch, rs), 0o644)
		exe := filepath.Join(dir, "x.exe")
		c := exec.Command("go", "build", "-o", exe, ".")
		c.Dir = dir
		c.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0", "GOFLAGS=", "GOWORK=off")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", arch, err, out)
		}
		f, err := pe.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		sec := f.Section(".rsrc")
		if sec == nil {
			t.Fatalf("%s: no resources", arch)
		}
		if d := f.OptionalHeader.(*pe.OptionalHeader64).DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_RESOURCE]; d.VirtualAddress != sec.VirtualAddress {
			t.Errorf("%s: Windows would look at %x, not %x", arch, d.VirtualAddress, sec.VirtualAddress)
		}
		b, _ := sec.Data()
		u32 := func(at uint32) uint32 { return binary.LittleEndian.Uint32(b[at:]) }
		// find follows id through the table at at.
		find := func(at, id uint32) uint32 {
			n := uint32(binary.LittleEndian.Uint16(b[at+14:]))
			for i := range n {
				if row := at + 16 + 8*i; u32(row) == id {
					return u32(row+4) &^ (1 << 31)
				}
			}
			t.Fatalf("%s: no %d", arch, id)
			return 0
		}
		for _, r := range rs {
			e := find(find(find(0, r.typ), r.id), english)
			at, size := u32(e)-sec.VirtualAddress, u32(e+4)
			if int(at+size) > len(b) || !bytes.Equal(b[at:at+size], r.data) {
				t.Errorf("%s: resource %d/%d is wrong", arch, r.typ, r.id)
			}
		}
		f.Close()
	}
	if v := versionInfo("1.2.3"); !bytes.Contains(v, utf16z("xynote")) || int(binary.LittleEndian.Uint16(v)) != len(v) {
		t.Error("the version is wrong")
	}
}
