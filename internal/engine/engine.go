// Package engine implements nitshift's HDR/SDR state machine over display and process interfaces.
package engine

import (
	"fmt"
	"sort"
	"time"

	"github.com/nasroht/nitshift/internal/config"
	"github.com/nasroht/nitshift/internal/display"
	"github.com/nasroht/nitshift/internal/procwatch"
)

// Event represents a state change emitted by nitshift.
type Event int

const (
	EventNone Event = iota
	EventSwitchedToSDR
	EventRestoredHDR
	EventManualOn
	EventManualOff
)

// Notifier receives transition notifications (e.g., logging or desktop OSD).
type Notifier interface {
	Notify(event Event, detail string)
}

// Engine tracks active denylisted processes and switches hardware HDR/SDR cleanly
// at launch and exit without overriding manual user toggles mid-session.
type Engine struct {
	ctrl     display.Controller
	procs    procwatch.Lister
	notifier Notifier
	cfg      config.Config
	now      func() time.Time

	sessionActive   bool
	managedSDR      bool
	restoreDeadline time.Time
}

// New creates a new state-machine Engine.
func New(ctrl display.Controller, procs procwatch.Lister, notifier Notifier, cfg config.Config) *Engine {
	return &Engine{
		ctrl:     ctrl,
		procs:    procs,
		notifier: notifier,
		cfg:      cfg,
		now:      time.Now,
	}
}

// UpdateConfig replaces the active rules/timings without resetting session ownership.
func (e *Engine) UpdateConfig(cfg config.Config) {
	e.cfg = cfg
}

// Step performs one poll-and-reconcile cycle.
func (e *Engine) Step() (Event, string, error) {
	running, err := e.procs.RunningExes()
	if err != nil {
		return EventNone, "", fmt.Errorf("enumerate processes: %w", err)
	}

	var matched []string
	for exe := range running {
		if e.cfg.MatchesDenylist(exe) {
			matched = append(matched, exe)
		}
	}
	sort.Strings(matched)

	if len(matched) > 0 {
		e.restoreDeadline = time.Time{}
		if e.sessionActive {
			return EventNone, matched[0], nil
		}

		e.sessionActive = true
		displays, err := e.ctrl.Query()
		if err != nil {
			return EventNone, matched[0], fmt.Errorf("query displays on launch of %s: %w", matched[0], err)
		}
		if !display.NeedsToggle(displays, false) {
			// User already had HDR turned off before launching the game; do not auto-enable on exit.
			e.managedSDR = false
			return EventNone, matched[0], nil
		}
		changed, err := e.ctrl.SetHDR(false)
		if err != nil {
			e.managedSDR = false
			return EventNone, matched[0], fmt.Errorf("switch to SDR for %s: %w", matched[0], err)
		}
		if changed > 0 {
			e.managedSDR = true
			e.emit(EventSwitchedToSDR, matched[0])
			return EventSwitchedToSDR, matched[0], nil
		}
		e.managedSDR = false
		return EventNone, matched[0], nil
	}

	// No denylisted games running.
	if !e.sessionActive {
		return EventNone, "", nil
	}
	if !e.managedSDR {
		e.sessionActive = false
		e.restoreDeadline = time.Time{}
		return EventNone, "", nil
	}

	cur := e.now()
	delay := time.Duration(e.cfg.RestoreDelayMS) * time.Millisecond
	if e.restoreDeadline.IsZero() && delay > 0 {
		e.restoreDeadline = cur.Add(delay)
		return EventNone, "", nil
	}
	if !e.restoreDeadline.IsZero() && cur.Before(e.restoreDeadline) {
		return EventNone, "", nil
	}

	changed, err := e.ctrl.SetHDR(true)
	e.restoreDeadline = time.Time{}
	e.managedSDR = false
	e.sessionActive = false
	if err != nil {
		return EventNone, "", fmt.Errorf("restore HDR after exit: %w", err)
	}
	if changed > 0 {
		e.emit(EventRestoredHDR, "")
		return EventRestoredHDR, "", nil
	}
	return EventNone, "", nil
}

func (e *Engine) emit(ev Event, detail string) {
	if e.notifier != nil && ev != EventNone {
		e.notifier.Notify(ev, detail)
	}
}
