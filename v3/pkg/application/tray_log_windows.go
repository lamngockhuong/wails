//go:build windows && !server

package application

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The tray's log lines say why a tray menu did not open (Warn) and trace the
// right click (Debug). They are written by one goroutine, in the order the
// UI thread made them and with the time it made them, so a trace reads as
// it happened and the UI thread never waits for the log.

// trayLogEntry is one tray line waiting to be written.
type trayLogEntry struct {
	app   *App
	at    time.Time
	level slog.Level
	msg   string
	args  []any
}

const trayLogQueueSize = 256

var (
	trayLogQueue   = make(chan trayLogEntry, trayLogQueueSize)
	trayLogStart   sync.Once
	trayLogDropped atomic.Uint64
)

// trayLog queues a tray line. A Debug line is skipped at once when the
// logger does not want it; a full queue drops the line, and the next line
// written says how many were dropped.
func trayLog(level slog.Level, msg string, args ...any) {
	app := globalApplication
	if app == nil {
		return
	}
	if level < slog.LevelWarn && (app.Logger == nil || !app.Logger.Enabled(context.Background(), level)) {
		return
	}
	trayLogStart.Do(func() { go trayLogLoop() })
	select {
	case trayLogQueue <- trayLogEntry{app: app, at: time.Now(), level: level, msg: msg, args: args}:
	default:
		trayLogDropped.Add(1)
	}
}

func trayLogLoop() {
	for e := range trayLogQueue {
		writeTrayLog(e)
	}
}

func writeTrayLog(e trayLogEntry) {
	defer handlePanic()
	// A warning goes to the app's WarningHandler when it has one, as
	// App.warning does, with the attributes appended as key=value.
	if e.level == slog.LevelWarn && e.app.options.WarningHandler != nil {
		withDropped(&e)
		var b strings.Builder
		b.WriteString(e.msg)
		for i := 0; i+1 < len(e.args); i += 2 {
			fmt.Fprintf(&b, " %v=%v", e.args[i], e.args[i+1])
		}
		e.app.options.WarningHandler(b.String())
		return
	}
	if e.app.Logger == nil {
		return
	}
	h := e.app.Logger.Handler()
	if !h.Enabled(context.Background(), e.level) {
		return
	}
	withDropped(&e)
	r := slog.NewRecord(e.at, e.level, e.msg, 0)
	r.Add(e.args...)
	_ = h.Handle(context.Background(), r)
}

// withDropped adds how many lines were dropped since the last one written
// to e, which is about to be written: the count stays when a line is not.
func withDropped(e *trayLogEntry) {
	if n := trayLogDropped.Swap(0); n > 0 {
		e.args = append(append([]any(nil), e.args...), "dropped", n)
	}
}

// trayClockStart is the base of trayClock: durations from it keep Go's
// monotonic clock reading, so a change of the wall clock changes nothing.
var trayClockStart = time.Now()

// trayClock is the time since trayClockStart, monotonic, in an int64 an
// atomic can hold.
func trayClock() time.Duration { return time.Since(trayClockStart) }
