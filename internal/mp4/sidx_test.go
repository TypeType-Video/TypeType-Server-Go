package mp4

import (
	"encoding/binary"
	"testing"
)

func box(kind string, body []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
	return append(append(out, kind...), body...)
}

// sidx builds a version 1 sidx box with one reference of each size and duration.
func sidx(timescale uint32, earliest uint64, refs ...[2]uint32) []byte {
	body := []byte{1, 0, 0, 0}
	body = binary.BigEndian.AppendUint32(body, 1)
	body = binary.BigEndian.AppendUint32(body, timescale)
	body = binary.BigEndian.AppendUint64(body, earliest)
	body = binary.BigEndian.AppendUint64(body, 0)
	body = binary.BigEndian.AppendUint32(body, uint32(len(refs)))
	for _, r := range refs {
		body = binary.BigEndian.AppendUint32(body, r[0])
		body = binary.BigEndian.AppendUint32(body, r[1])
		body = binary.BigEndian.AppendUint32(body, 0x90000000)
	}
	return box("sidx", body)
}

func TestFindSidxAfterTheMovieBox(t *testing.T) {
	head := append(box("ftyp", make([]byte, 16)), box("moov", make([]byte, 40))...)
	init := append(head, sidx(1000, 0, [2]uint32{10, 4000})...)
	if at := FindSidx(init); at != int64(len(head)) {
		t.Fatalf("got %d, want %d", at, len(head))
	}
	if at := FindSidx(head); at != -1 {
		t.Fatalf("got %d without a sidx", at)
	}
}

func TestReadSidxVersionOne(t *testing.T) {
	h := sidx(15360, 256, [2]uint32{100, 61952}, [2]uint32{50, 66560})
	ix, ok := ReadSidx(h, 0)
	if !ok || ix.Timescale != 15360 || ix.Earliest != 256 || len(ix.Parts) != 2 {
		t.Fatalf("got %+v %v", ix, ok)
	}
	end := int64(len(h))
	if ix.Parts[0] != (Subsegment{end, end + 99, 61952}) || ix.Parts[1] != (Subsegment{end + 100, end + 149, 66560}) {
		t.Fatalf("got %+v", ix.Parts)
	}
}

func TestReadSidxRefusesACutBox(t *testing.T) {
	h := sidx(1000, 0, [2]uint32{10, 4000})
	if _, ok := ReadSidx(h[:len(h)-4], 0); ok {
		t.Fatal("a cut box was read")
	}
}
