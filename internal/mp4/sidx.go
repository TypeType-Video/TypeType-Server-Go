// Package mp4 reads the few ISO BMFF boxes the server needs.
package mp4

import "encoding/binary"

// Subsegment is one entry of a sidx box: its byte range in the file and its duration in timescale ticks.
type Subsegment struct {
	Start, End int64
	Ticks      uint32
}

// Sidx is a segment index box.
type Sidx struct {
	Timescale uint32
	Earliest  uint64
	Parts     []Subsegment
}

// FindSidx returns the offset of the first top-level sidx box of h, or -1.
func FindSidx(h []byte) int64 {
	for at := int64(0); at+8 <= int64(len(h)); {
		size := int64(binary.BigEndian.Uint32(h[at:]))
		if string(h[at+4:at+8]) == "sidx" {
			return at
		}
		if size < 8 {
			return -1
		}
		at += size
	}
	return -1
}

// ReadSidx reads the sidx box at offset at of h; ok is false when there is none there or it is cut short.
func ReadSidx(h []byte, at int64) (Sidx, bool) {
	if at < 0 || at+8 > int64(len(h)) {
		return Sidx{}, false
	}
	b := h[at:]
	size := int64(binary.BigEndian.Uint32(b))
	if string(b[4:8]) != "sidx" || size < 8 || at+size > int64(len(h)) {
		return Sidx{}, false
	}
	p := 8
	need := func(n int) bool { return p+n <= len(b) }
	if !need(12) {
		return Sidx{}, false
	}
	version := b[p]
	ix := Sidx{Timescale: binary.BigEndian.Uint32(b[p+8:])}
	p += 12
	var first int64
	if version == 0 {
		if !need(8) {
			return Sidx{}, false
		}
		ix.Earliest = uint64(binary.BigEndian.Uint32(b[p:]))
		first = int64(binary.BigEndian.Uint32(b[p+4:]))
		p += 8
	} else {
		if !need(16) {
			return Sidx{}, false
		}
		ix.Earliest = binary.BigEndian.Uint64(b[p:])
		first = int64(binary.BigEndian.Uint64(b[p+8:]))
		p += 16
	}
	if !need(4) {
		return Sidx{}, false
	}
	count := int(binary.BigEndian.Uint16(b[p+2:]))
	p += 4
	if count == 0 || first < 0 || len(b)-p < count*12 {
		return Sidx{}, false
	}
	start := at + size + first
	ix.Parts = make([]Subsegment, 0, count)
	for range count {
		ref := int32(binary.BigEndian.Uint32(b[p:]))
		if ref <= 0 {
			return Sidx{}, false
		}
		ix.Parts = append(ix.Parts, Subsegment{Start: start, End: start + int64(ref) - 1, Ticks: binary.BigEndian.Uint32(b[p+4:])})
		start += int64(ref)
		p += 12
	}
	return ix, true
}
