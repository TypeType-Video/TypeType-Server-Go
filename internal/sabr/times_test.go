package sabr

import (
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"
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

func TestPullMediaTakesThePositionBackWhileItWaits(t *testing.T) {
	defer func(every time.Duration) { pullEvery = every }(pullEvery)
	pullEvery = 20 * time.Millisecond
	video := &track{f: &Format{Itag: 299}, segs: map[int]*Segment{}, live: map[int]*Segment{}, endSeq: 3,
		times: initTimes(initWithSidx(15360, 61952, 66560, 74752))}
	audio := &track{f: &Format{Itag: 140}, segs: map[int]*Segment{}, live: map[int]*Segment{}}
	s := &Session{tracks: [2]*track{video, audio}, Video: video.f, Audio: audio.f, changed: make(chan struct{})}
	got := make(chan bool)
	go func() {
		_, ok := s.PullMedia(context.Background(), 299, 3, time.Second)
		got <- ok
	}()
	waitFor(t, func() bool { return s.PlayerMs() == 8366 })
	s.SetPosition(0, 0, false)
	waitFor(t, func() bool { return s.PlayerMs() == 8366 })
	s.mu.Lock()
	video.segs[3] = &Segment{Seq: 3, StartMs: 8366, DurMs: 4867, done: true}
	s.notify()
	s.mu.Unlock()
	if !<-got {
		t.Fatal("the segment never came")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition not met in time")
}
