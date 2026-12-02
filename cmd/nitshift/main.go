// nitshift automatically shifts Windows HDR displays to hardware SDR for denylisted
// applications and restores HDR on exit without interfering with manual toggles.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nasroht/nitshift/internal/config"
	"github.com/nasroht/nitshift/internal/display"
	"github.com/nasroht/nitshift/internal/engine"
	"github.com/nasroht/nitshift/internal/instance"
	"github.com/nasroht/nitshift/internal/osd"
	"github.com/nasroht/nitshift/internal/procwatch"
)

const version = "0.1.0"

const watchMutexName = `Local\NitshiftWatchMutex`

type multiNotifier struct {
	osd *osd.HookNotifier
}

func (n *multiNotifier) Notify(ev engine.Event, detail string) {
	ts := time.Now().Format("15:04:05")
	switch ev {
	case engine.EventSwitchedToSDR:
		fmt.Fprintf(os.Stderr, "[%s] HDR -> SDR (%s detected)\n", ts, detail)
	case engine.EventRestoredHDR:
		fmt.Fprintf(os.Stderr, "[%s] SDR -> HDR (all denylisted games exited)\n", ts)
	case engine.EventManualOn:
		fmt.Fprintf(os.Stderr, "[%s] HDR enabled manually\n", ts)
	case engine.EventManualOff:
		fmt.Fprintf(os.Stderr, "[%s] SDR enabled manually\n", ts)
	}
	if n.osd != nil {
		n.osd.Notify(ev, detail)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `nitshift - automatic per-application Windows HDR/SDR switcher

Usage:
  nitshift status [--json] [--config PATH]   Show active display HDR state
  nitshift on [--config PATH]                Enable hardware HDR on supported displays
  nitshift off [--config PATH]               Switch supported displays to hardware SDR
  nitshift toggle [--config PATH]            Toggle hardware HDR <-> SDR
  nitshift watch [--config PATH] [--once]    Monitor processes and switch HDR/SDR automatically
  nitshift list [--config PATH]              Show SDR denylist & HDR allowlist rules
  nitshift init [--config PATH] [--force]    Write default configuration file
  nitshift version                           Print version`)
}

func resolveExplicitConfigFlag(name string, args []string) (configPath string, jsonOut bool, force bool, once bool, err error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	cfgFlag := fs.String("config", "", "Path to JSON config file")
	var jsonFlag, forceFlag, onceFlag *bool
	if name == "status" {
		jsonFlag = fs.Bool("json", false, "Output JSON")
	}
	if name == "init" {
		forceFlag = fs.Bool("force", false, "Overwrite existing config file")
	}
	if name == "watch" {
		onceFlag = fs.Bool("once", false, "Run a single reconciliation pass and exit")
	}
	if err = fs.Parse(args); err != nil {
		return
	}
	configPath = *cfgFlag
	if jsonFlag != nil {
		jsonOut = *jsonFlag
	}
	if forceFlag != nil {
		force = *forceFlag
	}
	if onceFlag != nil {
		once = *onceFlag
	}
	return
}

func runStatus(args []string) error {
	_, jsonOut, _, _, err := resolveExplicitConfigFlag("status", args)
	if err != nil {
		return err
	}
	ctrl := display.NewController()
	displays, err := ctrl.Query()
	if err != nil {
		return err
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(displays)
	}
	for i, d := range displays {
		mode := "SDR"
		if d.HDREnabled {
			mode = "HDR"
		}
		fmt.Printf("Display[%d] target=%d mode=%s supported=%v bpc=%d sdr_white=%.0f nits\n",
			i, d.TargetID, mode, d.HDRSupported, d.BitsPerChannel, d.SDRWhiteNits)
	}
	return nil
}

func runSetHDR(cmd string, args []string) error {
	cfgPath, _, _, _, err := resolveExplicitConfigFlag(cmd, args)
	if err != nil {
		return err
	}
	cfg, _, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	ctrl := display.NewController()
	notifier := osd.NewHookNotifier(cfg.OSDHook)

	target := true
	switch cmd {
	case "on":
		target = true
	case "off":
		target = false
	case "toggle":
		displays, qErr := ctrl.Query()
		if qErr != nil {
			return qErr
		}
		anyHDR := false
		for _, d := range displays {
			if d.HDRSupported && d.HDREnabled {
				anyHDR = true
				break
			}
		}
		target = !anyHDR
	}

	changed, err := ctrl.SetHDR(target)
	if err != nil {
		return err
	}
	mode := "SDR"
	ev := engine.EventManualOff
	if target {
		mode = "HDR"
		ev = engine.EventManualOn
	}
	if changed > 0 {
		notifier.Notify(ev, "")
	}
	fmt.Printf("mode=%s displays_changed=%d\n", mode, changed)
	return nil
}

func runList(args []string) error {
	cfgPath, _, _, _, err := resolveExplicitConfigFlag("list", args)
	if err != nil {
		return err
	}
	cfg, resolvedPath, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	running, _ := procwatch.NewLister().RunningExes()

	fmt.Printf("Config: %s (poll=%dms restore_delay=%dms osd=%v)\n",
		resolvedPath, cfg.PollIntervalMS, cfg.RestoreDelayMS, cfg.OSDHook.Enabled)

	fmt.Println("\nSDR Denylist:")
	deny := append([]string(nil), cfg.SDRDenylist...)
	sort.Slice(deny, func(i, j int) bool { return strings.ToLower(deny[i]) < strings.ToLower(deny[j]) })
	for _, exe := range deny {
		status := ""
		if _, ok := running[strings.ToLower(exe)]; ok {
			if cfg.MatchesDenylist(exe) {
				status = " [RUNNING -> SDR]"
			} else {
				status = " [RUNNING -> HDR OVERRIDE]"
			}
		}
		fmt.Printf("  - %s%s\n", exe, status)
	}

	fmt.Println("\nHDR Allowlist (precedence):")
	allow := append([]string(nil), cfg.HDRAllowlist...)
	sort.Slice(allow, func(i, j int) bool { return strings.ToLower(allow[i]) < strings.ToLower(allow[j]) })
	for _, exe := range allow {
		status := ""
		if _, ok := running[strings.ToLower(exe)]; ok {
			status = " [RUNNING -> HDR]"
		}
		fmt.Printf("  - %s%s\n", exe, status)
	}
	return nil
}

func runInit(args []string) error {
	cfgPath, _, force, _, err := resolveExplicitConfigFlag("init", args)
	if err != nil {
		return err
	}
	target := cfgPath
	if target == "" {
		var pErr error
		target, pErr = config.DefaultPath()
		if pErr != nil {
			return pErr
		}
	}
	if err := config.WriteDefault(target, force); err != nil {
		return err
	}
	fmt.Printf("Wrote default configuration to %s\n", target)
	return nil
}

func runWatch(args []string) error {
	cfgPath, _, _, once, err := resolveExplicitConfigFlag("watch", args)
	if err != nil {
		return err
	}
	cfg, resolvedPath, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	if !once {
		guard, acquired, mErr := instance.AcquireSingleInstance(watchMutexName)
		if mErr != nil {
			return fmt.Errorf("acquire instance lock: %w", mErr)
		}
		if !acquired {
			fmt.Fprintln(os.Stderr, "nitshift watch is already running; exiting.")
			return nil
		}
		defer guard.Release()
	}

	osdHook := osd.NewHookNotifier(cfg.OSDHook)
	notifier := &multiNotifier{osd: osdHook}
	eng := engine.New(display.NewController(), procwatch.NewLister(), notifier, cfg)

	var lastMod time.Time
	if st, sErr := os.Stat(resolvedPath); sErr == nil {
		lastMod = st.ModTime()
	}

	if _, _, sErr := eng.Step(); sErr != nil {
		fmt.Fprintf(os.Stderr, "nitshift watch warning: %v\n", sErr)
	}
	if once {
		return nil
	}

	fmt.Fprintf(os.Stderr, "nitshift v%s watching %d denylist / %d allowlist rules (poll=%dms, restore_delay=%dms)\n",
		version, len(cfg.SDRDenylist), len(cfg.HDRAllowlist), cfg.PollIntervalMS, cfg.RestoreDelayMS)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(time.Duration(cfg.PollIntervalMS) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-sigCh:
			return nil
		case <-ticker.C:
			if st, sErr := os.Stat(resolvedPath); sErr == nil && !st.ModTime().Equal(lastMod) {
				if nextCfg, _, lErr := config.Load(cfgPath); lErr == nil {
					lastMod = st.ModTime()
					if nextCfg.PollIntervalMS != cfg.PollIntervalMS {
						ticker.Reset(time.Duration(nextCfg.PollIntervalMS) * time.Millisecond)
					}
					cfg = nextCfg
					eng.UpdateConfig(cfg)
					osdHook.UpdateConfig(cfg.OSDHook)
					fmt.Fprintf(os.Stderr, "[%s] reloaded config (%s)\n", time.Now().Format("15:04:05"), resolvedPath)
				}
			}
			if _, _, sErr := eng.Step(); sErr != nil {
				fmt.Fprintf(os.Stderr, "[%s] error: %v\n", time.Now().Format("15:04:05"), sErr)
			}
		}
	}
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "status":
		err = runStatus(os.Args[2:])
	case "on", "off", "toggle":
		err = runSetHDR(os.Args[1], os.Args[2:])
	case "watch":
		err = runWatch(os.Args[2:])
	case "list":
		err = runList(os.Args[2:])
	case "init":
		err = runInit(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("nitshift %s\n", version)
	case "help", "--help", "-h":
		usage()
	default:
		err = fmt.Errorf("unknown command %q (run 'nitshift --help')", os.Args[1])
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "nitshift: %v\n", err)
		os.Exit(1)
	}
}
