package pdf

import (
	"encoding/binary"
	"errors"
	"sort"
)

// subsetTrueType keeps only the outlines of the given glyphs (and whatever
// their composites reference). Glyph IDs are preserved, so the content stream
// can use them directly with an Identity CID map; the emptied slots compress
// to almost nothing.
func subsetTrueType(data []byte, used map[uint16]bool) ([]byte, error) {
	tables, err := sfntTables(data)
	if err != nil {
		return nil, err
	}
	for _, t := range []string{"head", "hhea", "hmtx", "maxp", "loca", "glyf"} {
		if tables[t] == nil {
			return nil, errors.New("pdf: font has no " + t + " table")
		}
	}
	head := append([]byte(nil), tables["head"]...)
	n := int(binary.BigEndian.Uint16(tables["maxp"][4:]))
	loca, glyf := tables["loca"], tables["glyf"]
	long := binary.BigEndian.Uint16(head[50:]) == 1
	at := func(i int) int {
		if long {
			return int(binary.BigEndian.Uint32(loca[4*i:]))
		}
		return 2 * int(binary.BigEndian.Uint16(loca[2*i:]))
	}

	keep := map[uint16]bool{0: true}
	todo := []uint16{0}
	for g := range used {
		if int(g) < n && !keep[g] {
			keep[g] = true
			todo = append(todo, g)
		}
	}
	for len(todo) > 0 {
		g := int(todo[len(todo)-1])
		todo = todo[:len(todo)-1]
		for _, c := range components(glyf[at(g):at(g+1)]) {
			if int(c) < n && !keep[c] {
				keep[c] = true
				todo = append(todo, c)
			}
		}
	}

	var out []byte
	newLoca := make([]byte, 4*(n+1))
	for i := 0; i < n; i++ {
		binary.BigEndian.PutUint32(newLoca[4*i:], uint32(len(out)))
		if keep[uint16(i)] {
			out = append(out, glyf[at(i):at(i+1)]...)
			for len(out)%4 != 0 {
				out = append(out, 0)
			}
		}
	}
	binary.BigEndian.PutUint32(newLoca[4*n:], uint32(len(out)))
	binary.BigEndian.PutUint16(head[50:], 1)
	binary.BigEndian.PutUint32(head[8:], 0)

	dst := map[string][]byte{
		"head": head, "hhea": tables["hhea"], "hmtx": tables["hmtx"],
		"maxp": tables["maxp"], "loca": newLoca, "glyf": out,
	}
	for _, t := range []string{"cvt ", "fpgm", "prep"} {
		if tables[t] != nil {
			dst[t] = tables[t]
		}
	}
	return writeSFNT(dst), nil
}

// components lists the glyphs a composite glyph is built from.
func components(g []byte) []uint16 {
	if len(g) < 10 || int16(binary.BigEndian.Uint16(g)) >= 0 {
		return nil
	}
	var out []uint16
	for p := 10; p+4 <= len(g); {
		flags := binary.BigEndian.Uint16(g[p:])
		out = append(out, binary.BigEndian.Uint16(g[p+2:]))
		p += 4
		if flags&0x0001 != 0 {
			p += 4
		} else {
			p += 2
		}
		switch {
		case flags&0x0008 != 0:
			p += 2
		case flags&0x0040 != 0:
			p += 4
		case flags&0x0080 != 0:
			p += 8
		}
		if flags&0x0020 == 0 {
			break
		}
	}
	return out
}

func sfntTables(data []byte) (map[string][]byte, error) {
	if len(data) < 12 {
		return nil, errors.New("pdf: truncated font")
	}
	out := map[string][]byte{}
	for i := 0; i < int(binary.BigEndian.Uint16(data[4:])); i++ {
		r := data[12+16*i:]
		off, l := binary.BigEndian.Uint32(r[8:]), binary.BigEndian.Uint32(r[12:])
		if int(off+l) > len(data) {
			return nil, errors.New("pdf: bad font table")
		}
		out[string(r[:4])] = data[off : off+l]
	}
	return out, nil
}

func writeSFNT(tables map[string][]byte) []byte {
	tags := make([]string, 0, len(tables))
	for t := range tables {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	n := len(tags)
	sel := 0
	for 1<<(sel+1) <= n {
		sel++
	}
	buf := make([]byte, 12+16*n)
	binary.BigEndian.PutUint32(buf, 0x00010000)
	binary.BigEndian.PutUint16(buf[4:], uint16(n))
	binary.BigEndian.PutUint16(buf[6:], uint16(16<<sel))
	binary.BigEndian.PutUint16(buf[8:], uint16(sel))
	binary.BigEndian.PutUint16(buf[10:], uint16(16*n-16<<sel))
	headAt := 0
	for i, t := range tags {
		d := tables[t]
		if t == "head" {
			headAt = len(buf)
		}
		r := buf[12+16*i:]
		copy(r, t)
		binary.BigEndian.PutUint32(r[4:], checksum(d))
		binary.BigEndian.PutUint32(r[8:], uint32(len(buf)))
		binary.BigEndian.PutUint32(r[12:], uint32(len(d)))
		buf = append(buf, d...)
		for len(buf)%4 != 0 {
			buf = append(buf, 0)
		}
	}
	binary.BigEndian.PutUint32(buf[headAt+8:], 0xB1B0AFBA-checksum(buf))
	return buf
}

func checksum(d []byte) uint32 {
	var s uint32
	for i := 0; i < len(d); i += 4 {
		var w [4]byte
		copy(w[:], d[i:])
		s += binary.BigEndian.Uint32(w[:])
	}
	return s
}
