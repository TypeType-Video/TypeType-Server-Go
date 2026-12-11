package sabr

import (
	"net/url"

	"typetype.dev/server/internal/mp4"
)

// A live that just ended plays as a live DVR until YouTube has processed the recording: its streaming URL names
// the live broadcast, segments are numbered from 0, every one carries its own ftyp and moov, no init segment is
// ever sent and media headers have no duration. The session takes the init from the first segment of each track
// and times segments from their moof, so clients see the same init and media segments as for any video.

// liveSegmentMs is the segment length YouTube uses for live DVR; it only stands in for the last segment's length
// in the duration until that segment arrives.
const liveSegmentMs = 5000

func postLiveURL(raw string, live bool) bool {
	u, err := url.Parse(raw)
	return err == nil && !live && u.Query().Get("source") == "yt_live_broadcast"
}

// finishPostLiveLocked keeps the ftyp and moov of the first segment of the track as its init, retimes seg from its
// moof and moves its fragment to the front of its buffer (the buffer is freed from its first byte, so it cannot be resliced). False when
// seg is not a fragmented MP4 segment.
func (s *Session) finishPostLiveLocked(t *track, seg *Segment) bool {
	frag, ok := mp4.FirstFragment(seg.data)
	if !ok {
		return false
	}
	if !t.inited {
		if frag.InitEnd == 0 {
			return false
		}
		t.init, t.inited = append([]byte(nil), seg.data[:frag.InitEnd]...), true
		s.notify()
	}
	scale, ok := mp4.Timescale(t.init)
	if !ok || scale == 0 {
		return false
	}
	start := int64(frag.Start * 1000 / uint64(scale))
	seg.StartMs, seg.DurMs = start, int64((frag.Start+frag.Ticks)*1000/uint64(scale))-start
	seg.data = seg.data[:copy(seg.data, seg.data[frag.At:])]
	return true
}

// noteLiveHead reads the live metadata part: the last segment of the recording and when it starts.
func (s *Session) noteLiveHead(data []byte) {
	head, headMs := int(varintField(data, 3)), int64(varintField(data, 4))
	if head <= 0 {
		return
	}
	s.mu.Lock()
	for _, t := range s.tracks {
		if t != nil {
			t.endSeq = head
		}
	}
	s.liveEndMs = headMs + liveSegmentMs
	s.mu.Unlock()
}
