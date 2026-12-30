package notifications

import (
	"encoding/xml"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestEscapeNonBMP(t *testing.T) {
	type doc struct {
		Attr string `xml:"attr,attr"`
		Text string `xml:",chardata"`
	}
	for _, s := range []string{"", "done", "đã xong ✳", "🚀 done", "a & <b> 👩‍💻\n🎉🎉"} {
		in := doc{Attr: s, Text: s}
		raw, err := xml.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		got := escapeNonBMP(string(raw))
		if runes, units := utf8.RuneCountInString(got), len(utf16.Encode([]rune(got))); runes != units {
			t.Errorf("%q: %d runes but %d UTF-16 units", s, runes, units)
		}
		var back doc
		if err := xml.Unmarshal([]byte(got), &back); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		if back != in {
			t.Errorf("%q came back as %+v", s, back)
		}
	}
}
