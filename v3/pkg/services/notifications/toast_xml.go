package notifications

import (
	"fmt"
	"strings"
)

// escapeNonBMP writes every character above U+FFFF of an XML document as a
// numeric character reference. go-ole's NewHString gives WindowsCreateString
// the number of runes where it takes UTF-16 code units, so each such
// character (an emoji) would cut one unit off the end of the document, and
// LoadXml would refuse it: the toast would never show.
//
// Only text and attribute values of doc may hold such characters.
func escapeNonBMP(doc string) string {
	var b strings.Builder
	b.Grow(len(doc))
	for _, r := range doc {
		if r > 0xFFFF {
			fmt.Fprintf(&b, "&#x%X;", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
