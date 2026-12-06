package api

import "typetype.dev/server/internal/mp4"

type sidxPart struct {
	start, end int64
	seconds    float64
}

// sidxSegments is Mp4SegmentIndex.segments: the byte ranges a sidx box at indexStart lists.
func sidxSegments(h []byte, indexStart int64) [][2]int64 {
	parts := sidxTimeline(h, indexStart)
	if parts == nil {
		return nil
	}
	out := make([][2]int64, len(parts))
	for i, p := range parts {
		out[i] = [2]int64{p.start, p.end}
	}
	return out
}

// sidxTimeline reads the sidx box at indexStart: the byte range and the duration of every subsegment.
func sidxTimeline(h []byte, indexStart int64) []sidxPart {
	ix, ok := mp4.ReadSidx(h, indexStart)
	if !ok {
		return nil
	}
	out := make([]sidxPart, len(ix.Parts))
	for i, p := range ix.Parts {
		out[i] = sidxPart{start: p.Start, end: p.End}
		if ix.Timescale > 0 {
			out[i].seconds = float64(p.Ticks) / float64(ix.Timescale)
		}
	}
	return out
}
