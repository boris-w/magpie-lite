package imgmask

import (
	"image"
	"testing"
)

// The values the fixtures show: a made-up key, an email and a phone
// number, none of them anyone's.
const (
	fakeKey   = "sk-proj-Da7aPr3f1xQm9Wt4Ry2Lk8Vn"
	fakeMail  = "li.wei@northwind-labs.io"
	fakePhone = "13912345678"
)

// A reader's own edges for its characters are taken when they go left
// to right across the word, and left for a guess when they don't.
func TestBadEdgesGuessed(t *testing.T) {
	box := image.Rect(100, 0, 160, 10)
	// edges that leave a character no width are a reader's slip, not
	// where it is: the guess covers it
	w := Word{Text: "abcd", Box: box, Edges: []int{100, 160, 160, 160, 160}}
	if r := w.part("abcd", 3, 4); r.Empty() || r.Min.X > 145 || r.Max.X != 160 {
		t.Errorf("a reader's bad edges taken: %v", r)
	}
}

// A guessed cut never leaves a character of the value outside its box,
// in the monospace text a terminal or an editor shows: a long name in
// capitals before the value (or after it) was guessed wider than it is,
// and the cut put inside the value.
func TestGuessedCutLeavesNoneOfTheValue(t *testing.T) {
	const cw = 9
	for _, c := range []struct{ pre, val, post string }{
		{"MY_VERY_LONG_PRODUCTION_DATABASE_PASSWORD=", "q7x2m9k4w1z8p3v6n5b0c7y2t4r8s1d6f3g9h2j5k8l1a4e7u0", ""},
		{"AWS_SECRET_ACCESS_KEY=", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", ""},
		{"pw:", "q7x2m9k4w1z8p3v6", ";EXPORTED_FOR_THE_PRODUCTION_ENVIRONMENT"},
		{"key=", "sk-0123456789abcdefghij", ""},
	} {
		typed := c.pre + c.val + c.post
		n := len(typed)
		w := Word{Text: typed, Box: image.Rect(100, 0, 100+n*cw, 20)}
		r := w.part(typed, len(c.pre), len(c.pre)+len(c.val))
		start, end := 100+len(c.pre)*cw, 100+(len(c.pre)+len(c.val))*cw
		if r.Min.X > start || r.Max.X < end {
			t.Errorf("%s…: box %d to %d, value at %d to %d", c.pre, r.Min.X, r.Max.X, start, end)
		}
		// and the name before it stays mostly in sight
		if c.pre != "" && r.Min.X < start-2*cw {
			t.Errorf("%s…: box starts at %d, %d characters before the value", c.pre, r.Min.X, (start-r.Min.X)/cw)
		}
	}
}

// Words of a script written without spaces are joined without one, so a
// value split into characters by the reader is found whole.
func TestTextOfJoinsAsWritten(t *testing.T) {
	lines := []Line{
		{{Text: "电"}, {Text: "话", Space: spaced("电", "话")}, {Text: fakePhone, Space: spaced("话", fakePhone)}},
		{{Text: "mail"}, {Text: fakeMail, Space: true}},
	}
	text, pos := textOf(lines)
	if text != "电话 "+fakePhone+"\nmail "+fakeMail {
		t.Errorf("text %q", text)
	}
	if len(pos) != 5 || text[pos[2].start:pos[2].end] != fakePhone || pos[4].line != 1 {
		t.Errorf("at %+v", pos)
	}
}
