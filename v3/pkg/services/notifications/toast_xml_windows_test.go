//go:build windows

package notifications

import (
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// Every text a toast shows may hold an emoji: the title, the body, a
// button and the reply field.
func TestBuildToastXMLHasOneUnitPerRune(t *testing.T) {
	doc, err := (&windowsNotifier{}).buildToastXML(
		NotificationOptions{ID: "1", Title: "🚀 title", Body: "🎉 body"},
		&NotificationCategory{ID: "c", Actions: []NotificationAction{{ID: "a", Title: "✅👍"}},
			HasReplyField: true, ReplyPlaceholder: "💬", ReplyButtonTitle: "📨"}, "args")
	if err != nil {
		t.Fatal(err)
	}
	if runes, units := utf8.RuneCountInString(doc), len(utf16.Encode([]rune(doc))); runes != units {
		t.Errorf("%d runes but %d UTF-16 units:\n%s", runes, units, doc)
	}
}
