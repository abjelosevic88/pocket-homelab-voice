package speech

import "strings"

// ---- lines fitted to where they were said ----
//
// Whisper's timings for a line can run over a long silence: on a meeting's
// microphone side one line ran from 0:27 to 10:49 while the person said a few
// sentences at the start and nothing for nine minutes, so the person "spoke"
// over everyone and their share of the talk tripled. The channel's sound map
// (Sounding, after SplitStereo silenced the quiet and the echo) knows where
// there was sound: each line is fitted to it, and a line over a long silence
// is split there, its words shared by how long each part sounds.

const (
	fitPadMS = 1000 // a line's sound may lie this far outside its timings
	fitGapMS = 3000 // a silence this long inside a line splits it
)

// FitToSound shrinks each segment's timings to the sound in its channel (sound
// from Sounding, one entry per 100 ms). Without a sound map, or for a segment
// with no sound near it, the segment is kept as it is.
func FitToSound(segs []Segment, sound []bool) []Segment {
	if len(sound) == 0 {
		return segs
	}
	out := make([]Segment, 0, len(segs))
	for _, sg := range segs {
		out = append(out, fitOne(sg, sound)...)
	}
	return out
}

type run struct{ from, to int } // 100 ms windows, to inclusive

func fitOne(sg Segment, sound []bool) []Segment {
	from := max(0, int((sg.Start-fitPadMS)/100))
	to := min(len(sound)-1, int((sg.End+fitPadMS)/100))
	if from > to {
		return []Segment{sg} // past the end of the map: the timings, not silence
	}
	var runs []run
	for i := from; i <= to; i++ {
		if !sound[i] {
			continue
		}
		if n := len(runs); n > 0 && (i-runs[n-1].to)*100 <= fitGapMS {
			runs[n-1].to = i
		} else {
			runs = append(runs, run{i, i})
		}
	}
	if len(runs) == 0 {
		return []Segment{sg}
	}
	// a line only shrinks to its sound: sound in the pad is the drift, not more words
	span := func(r run) (int64, int64) {
		return max(int64(r.from)*100, sg.Start), min(int64(r.to+1)*100, sg.End)
	}
	kept := runs[:0]
	for _, r := range runs {
		if s, e := span(r); e > s {
			kept = append(kept, r)
		}
	}
	runs = kept
	if len(runs) == 0 {
		return []Segment{sg}
	}
	words := strings.Fields(sg.Text)
	if len(runs) == 1 || len(words) < 2 {
		first, _ := span(runs[0])
		_, last := span(runs[len(runs)-1])
		sg.Start, sg.End = first, last
		return []Segment{sg}
	}
	// the words shared out by how long each part sounds
	var total int64
	for _, r := range runs {
		total += int64(r.to - r.from + 1)
	}
	var out []Segment
	var done int64
	used := 0
	for k, r := range runs {
		done += int64(r.to - r.from + 1)
		upto := int((int64(len(words))*done + total/2) / total)
		if k == len(runs)-1 {
			upto = len(words)
		}
		if upto <= used {
			continue // too short a sound for a word of its own
		}
		s, e := span(r)
		out = append(out, Segment{Start: s, End: e, Text: strings.Join(words[used:upto], " "), Speaker: sg.Speaker})
		used = upto
	}
	return out
}
