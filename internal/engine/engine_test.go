package engine

import (
	"testing"
	"time"

	"github.com/nasroht/nitshift/internal/config"
	"github.com/nasroht/nitshift/internal/display"
)

type fakeDisplay struct {
	hdrSupported bool
	hdrEnabled   bool
	setCalls     []bool
}

func (f *fakeDisplay) Query() ([]display.Info, error) {
	return []display.Info{{
		TargetID:     4357,
		HDRSupported: f.hdrSupported,
		HDREnabled:   f.hdrEnabled,
	}}, nil
}

func (f *fakeDisplay) SetHDR(enabled bool) (int, error) {
	f.setCalls = append(f.setCalls, enabled)
	if f.hdrSupported && f.hdrEnabled != enabled {
		f.hdrEnabled = enabled
		return 1, nil
	}
	return 0, nil
}

type fakeLister struct {
	exes map[string]struct{}
}

func (f *fakeLister) RunningExes() (map[string]struct{}, error) {
	out := make(map[string]struct{}, len(f.exes))
	for k := range f.exes {
		out[k] = struct{}{}
	}
	return out, nil
}

func (f *fakeLister) set(names ...string) {
	m := make(map[string]struct{}, len(names))
	for _, n := range names {
		m[n] = struct{}{}
	}
	f.exes = m
}

type fakeNotifier struct {
	events []Event
}

func (n *fakeNotifier) Notify(ev Event, _ string) {
	n.events = append(n.events, ev)
}

func newTestHarness(hdrEnabled bool, cfg config.Config) (*Engine, *fakeDisplay, *fakeLister, *fakeNotifier, *time.Time) {
	now := time.Unix(1_700_000_000, 0)
	disp := &fakeDisplay{hdrSupported: true, hdrEnabled: hdrEnabled}
	procs := &fakeLister{exes: map[string]struct{}{}}
	notes := &fakeNotifier{}
	eng := New(disp, procs, notes, cfg)
	eng.now = func() time.Time { return now }
	return eng, disp, procs, notes, &now
}

func TestLaunchSwitchesToSDRAndRestoresAfterDebounce(t *testing.T) {
	eng, disp, procs, notes, now := newTestHarness(true, config.Default())

	// Launch WoW -> immediate switch to SDR.
	procs.set("wow.exe", "chrome.exe")
	ev, detail, err := eng.Step()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ev != EventSwitchedToSDR || detail != "wow.exe" || disp.hdrEnabled {
		t.Fatalf("expected HDR->SDR on launch, got ev=%v detail=%q hdr=%v", ev, detail, disp.hdrEnabled)
	}

	// Alt-Tab / next poll -> zero calls, respects manual Win+Alt+B mid-game.
	disp.hdrEnabled = true // simulate user pressing Win+Alt+B manually during WoW
	ev, _, err = eng.Step()
	if err != nil || ev != EventNone {
		t.Fatalf("expected no-op during active session, got ev=%v err=%v", ev, err)
	}
	if len(disp.setCalls) != 1 || !disp.hdrEnabled {
		t.Fatalf("engine must not fight manual Win+Alt+B mid-session: calls=%v hdr=%v", disp.setCalls, disp.hdrEnabled)
	}

	// Simulate normal SDR play and quit WoW -> debounce waits 2500ms before restore.
	disp.hdrEnabled = false
	procs.set("chrome.exe")
	ev, _, err = eng.Step()
	if err != nil || ev != EventNone || disp.hdrEnabled {
		t.Fatalf("expected restore debounce hold on initial exit, got ev=%v hdr=%v err=%v", ev, disp.hdrEnabled, err)
	}

	*now = now.Add(3 * time.Second)
	ev, _, err = eng.Step()
	if err != nil || ev != EventRestoredHDR || !disp.hdrEnabled {
		t.Fatalf("expected HDR restore after debounce, got ev=%v hdr=%v err=%v", ev, disp.hdrEnabled, err)
	}
	if len(notes.events) != 2 || notes.events[0] != EventSwitchedToSDR || notes.events[1] != EventRestoredHDR {
		t.Fatalf("unexpected notifications: %v", notes.events)
	}
}

func TestMultiGameAndRapidRestartDebounce(t *testing.T) {
	eng, disp, procs, _, now := newTestHarness(true, config.Default())

	procs.set("wow.exe", "x4.exe")
	if ev, _, _ := eng.Step(); ev != EventSwitchedToSDR || disp.hdrEnabled {
		t.Fatalf("expected switch to SDR")
	}

	// WoW exits, X4 stays running -> must stay in SDR.
	procs.set("x4.exe")
	if ev, _, _ := eng.Step(); ev != EventNone || disp.hdrEnabled {
		t.Fatalf("expected stay in SDR while second denylisted game runs")
	}

	// X4 exits -> debounce starts; then game restarts within 1s -> deadline cancels cleanly.
	procs.set()
	eng.Step()
	*now = now.Add(1 * time.Second)
	procs.set("wowclassic.exe")
	ev, _, _ := eng.Step()
	if ev != EventNone || disp.hdrEnabled {
		t.Fatalf("expected rapid restart within debounce window to cancel restore without flicker")
	}
}

func TestManualPreLaunchSDRIsRespectedOnExit(t *testing.T) {
	eng, disp, procs, notes, now := newTestHarness(false, config.Default())

	procs.set("wow.exe")
	if ev, _, _ := eng.Step(); ev != EventNone || len(disp.setCalls) != 0 {
		t.Fatalf("expected no display change when HDR was already manually off")
	}

	procs.set()
	*now = now.Add(5 * time.Second)
	if ev, _, _ := eng.Step(); ev != EventNone || disp.hdrEnabled || len(notes.events) != 0 {
		t.Fatalf("must not force HDR on after exit if HDR was off before launch")
	}
}

func TestAllowlistPreventsSDRSwitchAndHotReloadApplies(t *testing.T) {
	eng, disp, procs, _, _ := newTestHarness(true, config.Default())

	procs.set("doometernalx64vk.exe", "deathstranding.exe")
	if ev, _, _ := eng.Step(); ev != EventNone || !disp.hdrEnabled {
		t.Fatalf("expected allowlisted native-HDR games to stay in HDR")
	}

	cfg := config.Default()
	cfg.HDRAllowlist = append(cfg.HDRAllowlist, "WoW.exe")
	// Trigger UpdateConfig so WoW.exe becomes allowlisted dynamically.
	eng.UpdateConfig(configForTest(cfg.SDRDenylist, cfg.HDRAllowlist))
	procs.set("wow.exe")
	if ev, _, _ := eng.Step(); ev != EventNone || !disp.hdrEnabled {
		t.Fatalf("expected hot-reloaded allowlist to keep WoW in HDR")
	}
}

func configForTest(deny, allow []string) config.Config {
	cfg := config.Config{
		PollIntervalMS: 1000,
		RestoreDelayMS: 0,
		SDRDenylist:    deny,
		HDRAllowlist:   allow,
	}
	cfg.Normalize()
	return cfg
}
