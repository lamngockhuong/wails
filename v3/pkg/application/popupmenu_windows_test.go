//go:build windows && !server

package application

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

// trayLogRecord is one record the tray lines wrote, with its attributes.
type trayLogRecord struct {
	level slog.Level
	at    time.Time
	msg   string
	attrs map[string]any
}

type trayLogHandler struct {
	records chan trayLogRecord
	level   slog.Level
}

func (h trayLogHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }
func (h trayLogHandler) WithAttrs([]slog.Attr) slog.Handler           { return h }
func (h trayLogHandler) WithGroup(string) slog.Handler                { return h }
func (h trayLogHandler) Handle(_ context.Context, r slog.Record) error {
	rec := trayLogRecord{level: r.Level, at: r.Time, msg: r.Message, attrs: map[string]any{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.Any()
		return true
	})
	h.records <- rec
	return nil
}

// withTrayLog makes globalApplication an app whose logger, down to level,
// sends every record to the returned channel.
func withTrayLog(t *testing.T, opts Options, level slog.Level) chan trayLogRecord {
	t.Helper()
	records := make(chan trayLogRecord, 64)
	previous := globalApplication
	globalApplication = &App{options: opts, Logger: slog.New(trayLogHandler{records, level})}
	t.Cleanup(func() { globalApplication = previous })
	return records
}

// trayLines returns every tray line written before a sentinel queued now:
// the lines are written in order by one goroutine, so nothing written
// before the sentinel comes after it.
func trayLines(t *testing.T, records chan trayLogRecord) []trayLogRecord {
	t.Helper()
	trayLog(slog.LevelError, "tray sentinel")
	var got []trayLogRecord
	for {
		select {
		case rec := <-records:
			if rec.msg == "tray sentinel" {
				return got
			}
			got = append(got, rec)
		case <-time.After(5 * time.Second):
			t.Fatal("the sentinel was never written")
		}
	}
}

func newTrayPopup(t *testing.T, label string) *Win32Menu {
	t.Helper()
	menu := NewMenu()
	menu.Add(label)
	popup := NewPopupMenu(0, menu)
	t.Cleanup(popup.Destroy)
	popup.isTray = true
	return popup
}

// A tray menu asked to show while one has been showing for a while says
// so at Warn, with how long, and opens nothing.
func TestTrayMenuStillShowingWarns(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelInfo)
	popup := newTrayPopup(t, "Item")
	popup.isShowing.Store(true)
	defer popup.isShowing.Store(false)
	popup.shownAt.Store(int64(trayClock() - 5*time.Second))

	popup.ShowAt(10, 10)

	got := trayLines(t, records)
	if len(got) != 1 || got[0].level != slog.LevelWarn || got[0].msg != "tray menu not shown: one is still showing" {
		t.Fatalf("got %+v, want one Warn line", got)
	}
	if ms, ok := got[0].attrs["ms"].(int64); !ok || ms < 5000 || len(got[0].attrs) != 1 {
		t.Fatalf("attributes %v, want only ms >= 5000", got[0].attrs)
	}
}

// The WM_CONTEXTMENU that follows a right click's WM_RBUTTONUP reaches
// ShowAt while the menu that click opened has just started: a Debug line,
// not a Warn, so a working right click leaves no warning.
func TestTrayMenuSecondMessageOfAClickIsNoWarn(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelInfo)
	popup := newTrayPopup(t, "Item")
	popup.isShowing.Store(true)
	defer popup.isShowing.Store(false)
	popup.shownAt.Store(int64(trayClock()))

	popup.ShowAt(10, 10)

	if got := trayLines(t, records); len(got) != 0 {
		t.Fatalf("got %+v, want nothing with debug off", got)
	}

	records = withTrayLog(t, Options{}, slog.LevelDebug)
	popup.ShowAt(10, 10)
	got := trayLines(t, records)
	if len(got) != 1 || got[0].level != slog.LevelDebug || got[0].msg != "tray menu not shown: one is still showing" {
		t.Fatalf("got %+v, want one Debug line with debug on", got)
	}
}

// Another popup menu (a window's context menu) writes no tray line.
func TestPopupMenuNotTrayWritesNoTrayLine(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelDebug)
	menu := NewMenu()
	menu.Add("Item")
	popup := NewPopupMenu(0, menu)
	defer popup.Destroy()
	popup.isShowing.Store(true)
	defer popup.isShowing.Store(false)

	popup.ShowAt(10, 10)
	popup.ProcessCommand(MenuItemMsgID + 1)

	if got := trayLines(t, records); len(got) != 0 {
		t.Fatalf("got %+v, want no tray line", got)
	}
}

// TrackPopupMenuEx failing (here: no owner window) is a Warn with the
// thread's last error, after the Debug line on SetForegroundWindow, in that
// order and with the times they were made.
func TestTrayMenuTrackFailureWarns(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelDebug)
	popup := newTrayPopup(t, "Item")

	before := time.Now()
	popup.ShowAt(10, 10)
	after := time.Now()

	got := trayLines(t, records)
	if len(got) != 2 || got[0].msg != "tray menu foreground" || got[1].msg != "tray menu: TrackPopupMenuEx failed" ||
		got[1].level != slog.LevelWarn {
		t.Fatalf("got %+v, want the foreground line then the Warn line", got)
	}
	if code, ok := got[1].attrs["error"].(uint64); !ok || code == 0 {
		t.Fatalf("error attribute %#v, want a nonzero last error", got[1].attrs["error"])
	}
	for _, rec := range got {
		if rec.at.Before(before) || rec.at.After(after) {
			t.Fatalf("%q written at %v, not while ShowAt ran", rec.msg, rec.at)
		}
	}
	if popup.isShowing.Load() {
		t.Fatal("isShowing still set after the failed show")
	}
}

// A command coming back from the tray menu is traced, with no row's label.
func TestTrayMenuCommandTraced(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelDebug)
	popup := newTrayPopup(t, "Secret label")

	popup.ProcessCommand(commandIDOf(popup, popup.menuData.items[0]))
	popup.ProcessCommand(MenuItemMsgID) // never handed out

	got := trayLines(t, records)
	if len(got) != 2 {
		t.Fatalf("got %+v, want two lines", got)
	}
	for i, known := range []bool{true, false} {
		rec := got[i]
		if rec.level != slog.LevelDebug || rec.msg != "tray menu command" || rec.attrs["known"] != known || len(rec.attrs) != 1 {
			t.Fatalf("got %v %q %v, want Debug tray menu command known=%v only", rec.level, rec.msg, rec.attrs, known)
		}
	}
}

// With debug off a Debug tray line is skipped before it is queued.
func TestTrayLogSkipsDebugWhenOff(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelInfo)
	popup := newTrayPopup(t, "Item")

	popup.ProcessCommand(MenuItemMsgID + 1)

	if got := trayLines(t, records); len(got) != 0 {
		t.Fatalf("got %+v, want nothing", got)
	}
}

// A full queue drops lines, and the next line written says how many.
func TestTrayLogCountsDropped(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelDebug)
	trayLines(t, records) // the queue is empty
	trayLogDropped.Store(2)
	trayLog(slog.LevelDebug, "tray probe")
	got := trayLines(t, records)
	if len(got) != 1 || got[0].attrs["dropped"] != uint64(2) {
		t.Fatalf("got %+v, want dropped=2 on the next line", got)
	}
}

// A line the logger no longer wants when it is written (debug turned off
// meanwhile) leaves the dropped count for the next line written.
func TestTrayLogKeepsDroppedForAWrittenLine(t *testing.T) {
	records := withTrayLog(t, Options{}, slog.LevelInfo)
	trayLines(t, records) // the queue is empty
	trayLogDropped.Store(2)
	writeTrayLog(trayLogEntry{app: globalApplication, at: time.Now(), level: slog.LevelDebug, msg: "tray probe"})
	trayLog(slog.LevelWarn, "tray probe")
	got := trayLines(t, records)
	if len(got) != 1 || got[0].level != slog.LevelWarn || got[0].attrs["dropped"] != uint64(2) {
		t.Fatalf("got %+v, want the Warn line with dropped=2", got)
	}
}

// An app's WarningHandler gets a tray warning with its attributes as
// key=value; its logger gets nothing.
func TestTrayLogWarningHandler(t *testing.T) {
	got := make(chan string, 4)
	records := withTrayLog(t, Options{WarningHandler: func(msg string) { got <- msg }}, slog.LevelDebug)

	trayLog(slog.LevelWarn, "tray menu: TrackPopupMenuEx failed", "error", uint32(1400))

	if lines := trayLines(t, records); len(lines) != 0 {
		t.Fatalf("the logger got %+v", lines)
	}
	select {
	case msg := <-got:
		if msg != "tray menu: TrackPopupMenuEx failed error=1400" {
			t.Fatalf("WarningHandler got %q", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WarningHandler not called")
	}
}
