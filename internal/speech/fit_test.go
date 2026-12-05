package speech

import "testing"

func soundAt(n int, on ...[2]int) []bool {
	s := make([]bool, n)
	for _, r := range on {
		for i := r[0]; i < r[1]; i++ {
			s[i] = true
		}
	}
	return s
}

func TestFitToSound(t *testing.T) {
	// a line from 0:27 to 10:49 said in 0:27–1:10 and 10:30–10:49
	sound := soundAt(7000, [2]int{275, 700}, [2]int{6300, 6490})
	text := "one two three four five six seven eight nine ten eleven twelve thirteen"
	got := FitToSound([]Segment{{Start: 27520, End: 649390, Text: text, Speaker: "You"}}, sound)
	if len(got) != 2 {
		t.Fatalf("split: %+v", got)
	}
	if got[0].Start != 27520 || got[0].End != 70000 || got[1].Start != 630000 || got[1].End != 649000 {
		t.Fatalf("timings: %+v", got)
	}
	if got[0].Text+" "+got[1].Text != text || got[0].Text != "one two three four five six seven eight nine" || got[1].Speaker != "You" {
		t.Fatalf("words: %q | %q", got[0].Text, got[1].Text)
	}

	// short pauses stay one line, trimmed to its sound
	sound = soundAt(300, [2]int{20, 50}, [2]int{70, 90})
	got = FitToSound([]Segment{{Start: 0, End: 25000, Text: "a b c"}}, sound)
	if len(got) != 1 || got[0].Start != 2000 || got[0].End != 9000 {
		t.Fatalf("trimmed: %+v", got)
	}

	// never longer than whisper said: sound just outside is the drift
	got = FitToSound([]Segment{{Start: 3000, End: 5000, Text: "a b"}}, soundAt(100, [2]int{25, 55}))
	if len(got) != 1 || got[0].Start != 3000 || got[0].End != 5000 {
		t.Fatalf("not longer: %+v", got)
	}

	// no sound near it, or no map: as it was
	seg := []Segment{{Start: 1000, End: 2000, Text: "x y"}}
	if got = FitToSound(seg, soundAt(100)); got[0] != seg[0] {
		t.Fatalf("silent: %+v", got)
	}
	if got = FitToSound(seg, nil); got[0] != seg[0] {
		t.Fatalf("no map: %+v", got)
	}
	// past the end of the map
	if got = FitToSound([]Segment{{Start: 50000, End: 60000, Text: "z"}}, soundAt(100)); got[0].Start != 50000 {
		t.Fatalf("past end: %+v", got)
	}
}
