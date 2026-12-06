package sabr

import "typetype.dev/server/internal/mp4"

// initTimes times every segment from the sidx a fragmented MP4 init carries, in milliseconds taken from the
// cumulative ticks so rounding never drifts; nil when the init has none, as a WebM init.
func initTimes(init []byte) []SegTime {
	ix, ok := mp4.ReadSidx(init, mp4.FindSidx(init))
	if !ok || ix.Timescale == 0 {
		return nil
	}
	scale := uint64(ix.Timescale)
	ms := func(ticks uint64) int64 { return int64(ticks * 1000 / scale) }
	out := make([]SegTime, len(ix.Parts))
	ticks := ix.Earliest
	for i, p := range ix.Parts {
		start := ms(ticks)
		ticks += uint64(p.Ticks)
		out[i] = SegTime{start, ms(ticks) - start}
	}
	return out
}

// exactTimes is the init's timeline when it lists every segment of the track.
func (t *track) exactTimes() []SegTime {
	if t.endSeq > 0 && len(t.times) == t.endSeq {
		return t.times
	}
	return nil
}
