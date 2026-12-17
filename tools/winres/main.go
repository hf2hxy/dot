// Command winres gives the Windows app its icon and name. It writes
// cmd/dot/rsrc_windows_<arch>.syso, which go build links in by itself.
//
//	go run ./tools/winres -version 0.11.0
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

func main() {
	version := flag.String("version", "0.0.0", "the app's version")
	ico := flag.String("icon", "assets/dot.ico", "the icon")
	out := flag.String("out", "cmd/dot", "the folder to write to")
	flag.Parse()
	icon, err := os.ReadFile(*ico)
	if err != nil {
		log.Fatal(err)
	}
	rs, err := resources(icon, *version)
	if err != nil {
		log.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		p := filepath.Join(*out, "rsrc_windows_"+arch+".syso")
		if err := os.WriteFile(p, object(arch, rs), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// Resource types.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
)

const english = 0x0409

type resource struct {
	typ, id uint32
	data    []byte
}

// resources are the icon (ID 1, which Gio gives its windows) and the
// version, in the order Windows wants: by type, then ID.
func resources(ico []byte, version string) ([]resource, error) {
	le := binary.LittleEndian
	if len(ico) < 6 || le.Uint16(ico[2:]) != 1 {
		return nil, errors.New("not an .ico file")
	}
	n := int(le.Uint16(ico[4:]))
	if len(ico) < 6+16*n {
		return nil, errors.New("the icon is cut short")
	}
	var out []resource
	group := bytes.Clone(ico[:6])
	for i := range n {
		e := ico[6+16*i:][:16]
		size, at := uint64(le.Uint32(e[8:])), uint64(le.Uint32(e[12:]))
		if at+size > uint64(len(ico)) {
			return nil, errors.New("the icon is cut short")
		}
		out = append(out, resource{rtIcon, uint32(i + 1), ico[at : at+size]})
		group = le.AppendUint16(append(group, e[:12]...), uint16(i+1))
	}
	return append(out, resource{rtGroupIcon, 1, group}, resource{rtVersion, 1, versionInfo(version)}), nil
}

// versionInfo is a VS_VERSIONINFO: what Windows calls the app.
func versionInfo(version string) []byte {
	le := binary.LittleEndian
	var v [4]uint32
	for i, s := range strings.SplitN(version, ".", 4) {
		n, _ := strconv.ParseUint(s, 10, 16)
		v[i] = uint32(n)
	}
	var fixed []byte
	hi, lo := v[0]<<16|v[1], v[2]<<16|v[3]
	for _, x := range []uint32{0xfeef04bd, 0x10000, hi, lo, hi, lo, 0x3f, 0, 0x40004 /* Windows */, 1 /* an app */, 0, 0, 0} {
		fixed = le.AppendUint32(fixed, x)
	}
	var strs [][]byte
	for _, s := range [][2]string{{"CompanyName", "xynote"}, {"FileDescription", "xynote"}, {"FileVersion", version},
		{"InternalName", "xynote"}, {"OriginalFilename", "xynote.exe"}, {"ProductName", "xynote"}, {"ProductVersion", version}} {
		val := utf16z(s[1])
		strs = append(strs, block(s[0], 1, val, len(val)/2))
	}
	lang := le.AppendUint16(le.AppendUint16(nil, english), 1200)
	return block("VS_VERSION_INFO", 0, fixed, len(fixed),
		block("StringFileInfo", 1, nil, 0, block("040904b0", 1, nil, 0, strs...)),
		block("VarFileInfo", 1, nil, 0, block("Translation", 0, lang, len(lang))))
}

func utf16z(s string) []byte {
	var b []byte
	for _, u := range append(utf16.Encode([]rune(s)), 0) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

func pad(b []byte, to int) []byte {
	for len(b)%to != 0 {
		b = append(b, 0)
	}
	return b
}

// block is one piece of a version resource, with those inside it.
func block(key string, typ uint16, value []byte, valueLen int, inside ...[]byte) []byte {
	le := binary.LittleEndian
	b := append([]byte{0, 0}, le.AppendUint16(le.AppendUint16(nil, uint16(valueLen)), typ)...)
	b = append(pad(append(b, utf16z(key)...), 4), value...)
	for _, in := range inside {
		b = append(pad(b, 4), in...)
	}
	le.PutUint16(b, uint16(len(b)))
	return b
}

// object is a COFF object file with the resources as its .rsrc section.
func object(arch string, rs []resource) []byte {
	machine, reloc := uint16(0x8664), uint16(3) // IMAGE_REL_AMD64_ADDR32NB
	if arch == "arm64" {
		machine, reloc = 0xaa64, 2 // IMAGE_REL_ARM64_ADDR32NB
	}
	sec, fix := section(rs)
	const head, secHead = 20, 40
	relocs := head + secHead + len(sec)
	symbols := relocs + 10*len(fix)

	var b bytes.Buffer
	put := func(vs ...any) {
		for _, v := range vs {
			binary.Write(&b, binary.LittleEndian, v)
		}
	}
	name := [8]byte{'.', 'r', 's', 'r', 'c'}
	put(machine, uint16(1), uint32(0), uint32(symbols), uint32(1), uint16(0), uint16(0))
	put(name, uint32(0), uint32(0), uint32(len(sec)), uint32(head+secHead), uint32(relocs), uint32(0),
		uint16(len(fix)), uint16(0), uint32(0x40000040)) // data, readable
	put(sec)
	for _, at := range fix {
		put(at, uint32(0), reloc)
	}
	put(name, uint32(0), int16(1), uint16(0), uint8(3), uint8(0)) // the section's symbol
	put(uint32(4))                                                // no long names
	return b.Bytes()
}

// section lays the resources out as Windows looks them up (type, then ID,
// then language), and says where its addresses are, for the linker to fix.
func section(rs []resource) (sec []byte, fix []uint32) {
	le := binary.LittleEndian
	var types []uint32
	of := map[uint32][]resource{}
	for _, r := range rs {
		if len(of[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		of[r.typ] = append(of[r.typ], r)
	}
	dir := func(n int) int { return 16 + 8*n }
	// Where each part starts: the tables, then an entry for each resource,
	// then their data.
	ids := dir(len(types))
	langs := ids
	for _, t := range types {
		langs += dir(len(of[t]))
	}
	entries := langs + dir(1)*len(rs)
	data := entries + 16*len(rs)

	const sub = 1 << 31 // leads to another table
	table := func(n int) {
		sec = append(sec, make([]byte, 12)...)
		sec = le.AppendUint16(le.AppendUint16(sec, 0), uint16(n))
	}
	row := func(id uint32, at int, flag uint32) { sec = le.AppendUint32(le.AppendUint32(sec, id), uint32(at)|flag) }
	table(len(types))
	at := ids
	for _, t := range types {
		row(t, at, sub)
		at += dir(len(of[t]))
	}
	i := 0
	for _, t := range types {
		table(len(of[t]))
		for _, r := range of[t] {
			row(r.id, langs+dir(1)*i, sub)
			i++
		}
	}
	for i := range rs {
		table(1)
		row(english, entries+16*i, 0)
	}
	var body []byte
	for _, t := range types {
		for _, r := range of[t] {
			body = pad(body, 8)
			fix = append(fix, uint32(len(sec)))
			for _, v := range []uint32{uint32(pad8(data) + len(body)), uint32(len(r.data)), 0, 0} {
				sec = le.AppendUint32(sec, v)
			}
			body = append(body, r.data...)
		}
	}
	if len(sec) != data {
		panic(fmt.Sprintf("resources: %d bytes of tables, not %d", len(sec), data))
	}
	return pad(append(pad(sec, 8), body...), 8), fix
}

func pad8(n int) int { return (n + 7) &^ 7 }
