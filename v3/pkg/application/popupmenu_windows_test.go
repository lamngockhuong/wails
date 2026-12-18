//go:build windows && !server

package application

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// trayLogRecord is one record the tray lines wrote, with its attributes.
type trayLogRecord struct {
	level slog.Level
	msg   string
	attrs map[string]any
}

type trayLogHandler struct{ records chan trayLogRecord }

func (h trayLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h trayLogHandler) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h trayLogHandler) WithGroup(string) slog.Handler            { return h }
func (h trayLogHandler) Handle(_ context.Context, r slog.Record) error {
	rec := trayLogRecord{level: r.Level, msg: r.Message, attrs: map[string]any{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.Any()
		return true
	})
	h.records <- rec
	return nil
}

// withTrayLog makes globalApplication an app whose logger sends every record
// to the returned channel (the lines are written from goroutines).
func withTrayLog(t *testing.T, opts Options) chan trayLogRecord {
	t.Helper()
	records := make(chan trayLogRecord, 16)
	previous := globalApplication
	globalApplication = &App{options: opts, Logger: slog.New(trayLogHandler{records})}
	t.Cleanup(func() { globalApplication = previous })
	return records
}

func nextTrayRecord(t *testing.T, records chan trayLogRecord) trayLogRecord {
	t.Helper()
	select {
	case rec := <-records:
		return rec
	case <-time.After(5 * time.Second):
		t.Fatal("no log record written")
	}
	return trayLogRecord{}
}

func noTrayRecord(t *testing.T, records chan trayLogRecord) {
	t.Helper()
	select {
	case rec := <-records:
		t.Fatalf("unexpected log record %q", rec.msg)
	case <-time.After(200 * time.Millisecond):
	}
}

// A tray menu asked to show while one is still showing says so at Warn,
// once, and opens nothing.
func TestTrayMenuStillShowingWarns(t *testing.T) {
	records := withTrayLog(t, Options{})
	menu := NewMenu()
	menu.Add("Item")
	popup := NewPopupMenu(0, menu)
	defer popup.Destroy()
	popup.isTray = true
	popup.isShowing.Store(true)
	defer popup.isShowing.Store(false)

	popup.ShowAt(10, 10)

	rec := nextTrayRecord(t, records)
	if rec.level != slog.LevelWarn || rec.msg != "tray menu not shown: one is still showing" {
		t.Fatalf("got %v %q, want the Warn line", rec.level, rec.msg)
	}
	if len(rec.attrs) != 0 {
		t.Fatalf("attributes %v, want none", rec.attrs)
	}
	noTrayRecord(t, records)
}

// Another popup menu (a window's context menu) writes no tray line.
func TestPopupMenuNotTrayWritesNoTrayLine(t *testing.T) {
	records := withTrayLog(t, Options{})
	menu := NewMenu()
	menu.Add("Item")
	popup := NewPopupMenu(0, menu)
	defer popup.Destroy()
	popup.isShowing.Store(true)
	defer popup.isShowing.Store(false)

	popup.ShowAt(10, 10)
	popup.ProcessCommand(MenuItemMsgID + 1)

	noTrayRecord(t, records)
}

// TrackPopupMenuEx failing (here: no owner window) is a Warn with the
// thread's last error, after the Debug line on SetForegroundWindow.
func TestTrayMenuTrackFailureWarns(t *testing.T) {
	records := withTrayLog(t, Options{})
	menu := NewMenu()
	menu.Add("Item")
	popup := NewPopupMenu(0, menu)
	defer popup.Destroy()
	popup.isTray = true

	popup.ShowAt(10, 10)

	var warn trayLogRecord
	for i := 0; i < 2; i++ {
		rec := nextTrayRecord(t, records)
		if !strings.HasPrefix(rec.msg, "tray") {
			t.Fatalf("message %q does not start with tray", rec.msg)
		}
		if rec.level == slog.LevelWarn {
			warn = rec
		} else if rec.msg != "tray menu foreground" {
			t.Fatalf("unexpected Debug line %q", rec.msg)
		}
	}
	if warn.msg != "tray menu: TrackPopupMenuEx failed" {
		t.Fatalf("Warn line %q, want the TrackPopupMenuEx one", warn.msg)
	}
	if code, ok := warn.attrs["error"].(uint64); !ok || code == 0 {
		t.Fatalf("error attribute %#v, want a nonzero last error", warn.attrs["error"])
	}
	if popup.isShowing.Load() {
		t.Fatal("isShowing still set after the failed show")
	}
}

// A command coming back from the tray menu is traced, with no row's label.
func TestTrayMenuCommandTraced(t *testing.T) {
	records := withTrayLog(t, Options{})
	menu := NewMenu()
	menu.Add("Secret label")
	popup := NewPopupMenu(0, menu)
	defer popup.Destroy()
	popup.isTray = true

	for _, tc := range []struct {
		id    int
		known bool
	}{{MenuItemMsgID + 1, true}, {MenuItemMsgID + 99, false}} {
		popup.ProcessCommand(tc.id)
		rec := nextTrayRecord(t, records)
		if rec.level != slog.LevelDebug || rec.msg != "tray menu command" || rec.attrs["known"] != tc.known {
			t.Fatalf("got %v %q %v, want Debug tray menu command known=%v", rec.level, rec.msg, rec.attrs, tc.known)
		}
		if len(rec.attrs) != 1 {
			t.Fatalf("attributes %v, want only known", rec.attrs)
		}
	}
}

// An app's WarningHandler gets the warning with its attributes as key=value.
func TestWarnAttrsWarningHandler(t *testing.T) {
	got := make(chan string, 1)
	records := withTrayLog(t, Options{WarningHandler: func(msg string) { got <- msg }})

	globalApplication.warnAttrs("tray menu: TrackPopupMenuEx failed", "error", uint32(1400))

	select {
	case msg := <-got:
		if msg != "tray menu: TrackPopupMenuEx failed error=1400" {
			t.Fatalf("WarningHandler got %q", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WarningHandler not called")
	}
	noTrayRecord(t, records)
}
