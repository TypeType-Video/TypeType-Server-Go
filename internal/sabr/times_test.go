package sabr

import (
	"context"
	"encoding/binary"
	"slices"
	"testing"
)

// initWithSidx is a minimal init: a moov box, then a version 0 sidx listing durations in ticks of timescale.
func initWithSidx(timescale uint32, durations ...uint32) []byte {
	body := []byte{0, 0, 0, 0}
	body = binary.BigEndian.AppendUint32(body, 1)
	body = binary.BigEndian.AppendUint32(body, timescale)
	body = binary.BigEndian.AppendUint32(body, 0)
	body = binary.BigEndian.AppendUint32(body, 0)
	body = binary.BigEndian.AppendUint32(body, uint32(len(durations)))
	for _, d := range durations {
		body = binary.BigEndian.AppendUint32(body, 1000)
		body = binary.BigEndian.AppendUint32(body, d)
		body = binary.BigEndian.AppendUint32(body, 0x90000000)
	}
	moov := binary.BigEndian.AppendUint32(nil, 16)
	moov = append(moov, "moov"...)
	moov = append(moov, make([]byte, 8)...)
	sidx := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
	return append(append(moov, append(sidx, "sidx"...)...), body...)
}

func TestInitTimesNeverDrift(t *testing.T) {
	got := initTimes(initWithSidx(15360, 61952, 66560, 74752))
	want := []SegTime{{0, 4033}, {4033, 4333}, {8366, 4867}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if initTimes(make([]byte, 32)) != nil {
		t.Fatal("an init without a sidx has no timeline")
	}
}

func TestIndexAndEstimateFollowTheInitTimeline(t *testing.T) {
	s := &Session{tracks: [2]*track{}}
	tr := &track{f: &Format{Itag: 299, DurationMs: "20000"}, segs: map[int]*Segment{1: {Seq: 1, StartMs: 0, DurMs: 4_033, done: true}}, endSeq: 3,
		times: initTimes(initWithSidx(15360, 61952, 66560, 74752))}
	s.tracks[videoTrack], s.Video = tr, tr.f
	if got := s.Index(context.Background(), 299, 0); !slices.Equal(got, tr.times) {
		t.Fatalf("index %v, want %v", got, tr.times)
	}
	if at, ok := tr.estimate(3); !ok || at != 8366 {
		t.Fatalf("segment 3 estimated at %d %v, want 8366", at, ok)
	}
	tr.endSeq = 4
	if at, _ := tr.estimate(3); at != 8066 {
		t.Fatalf("a timeline that misses segments is not trusted: got %d", at)
	}
}
