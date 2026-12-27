// Command gmmkctl controls the lighting and sleep timers of a Glorious
// GMMK 3 PRO HE keyboard without the vendor software.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gmmkctl/keyboard"
	"gmmkctl/protocol"
)

const usage = `gmmkctl controls the lighting and sleep timers of a Glorious GMMK 3 PRO HE.

Usage:
  gmmkctl [global flags] <command> [arguments]

Commands:
  devices                  list the keyboards and dongles that were found
  status [--json]          firmware, profile, battery and sleep timers (read only;
                           over the dongle: battery level only)
  side   [on|off] [flags]  the two side light bars
  keys   [on|off] [flags]  the key backlight
  lights [on|off] [flags]  both zones together
  sleep  [flags]           show or change the sleep timers (experimental)
  log    [flags]           append battery readings to a CSV file (read only)
  effects                  list the lighting effect names

Lighting flags:
  --effect name            see "gmmkctl effects" (default: static)
  --color rrggbb|rainbow   a colour, or let the keyboard cycle colours
  --brightness 0-100       percent; the keyboard has 20 steps
  --speed 0-100            percent; the keyboard has 20 steps

Sleep flags:
  --idle 2m|never          set both wireless idle fields ('never' sets 0)
  --deep 30m|core          experimental wireless deep setting (core = 65535)
  --yes                    apply without asking

Log flags:
  --every 5m               time between readings (30s or more)
  --for 4h                 stop after this long (default: run until stopped)
  --out file.csv           where to write (default: battery-log.csv in the
                           gmmkctl settings folder)

Global flags, accepted before or after the command:
  --via cable|dongle       which connection to use (default: cable if present)
  --dry-run                show the frames a change would send; send nothing
  -v                       log every frame sent and received

Examples:
  gmmkctl status
  gmmkctl side off
  gmmkctl side on --color ff8800 --brightness 30
  gmmkctl keys --brightness 40
  gmmkctl sleep --idle 2m
`

type globals struct {
	via     string
	dryRun  bool
	verbose bool
}

// flagSet returns a flag set that also accepts the global flags, so they work
// on either side of the command name.
func (g *globals) flagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&g.via, "via", g.via, "")
	fs.BoolVar(&g.dryRun, "dry-run", g.dryRun, "")
	fs.BoolVar(&g.verbose, "v", g.verbose, "")
	return fs
}

// parse parses args and rejects leftover positional arguments.
func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w (run \"gmmkctl help\")", err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q (run \"gmmkctl help\")", fs.Arg(0))
	}
	return nil
}

// link turns --via into a link; empty means no preference.
func (g *globals) link() (keyboard.Link, error) {
	switch g.via {
	case "":
		return "", nil
	case "cable":
		return keyboard.LinkCable, nil
	case "dongle":
		return keyboard.LinkDongle, nil
	}
	return "", fmt.Errorf("--via %q: want cable or dongle", g.via)
}

func (g *globals) open() (*keyboard.Keyboard, error) {
	link, err := g.link()
	if err != nil {
		return nil, err
	}
	kb, err := keyboard.Open(link)
	if err != nil {
		return nil, err
	}
	kb.DryRun = g.dryRun
	kb.Trace = g.trace
	return kb, nil
}

// trace prints frames to stderr: all of them with -v, and the frames a dry
// run holds back in any case.
func (g *globals) trace(dir string, frame []byte) {
	label := "send      "
	switch dir {
	case "recv":
		label = "recv      "
	case "skip":
		label = "would send"
	}
	if dir != "skip" && !g.verbose {
		return
	}
	fmt.Fprintf(os.Stderr, "%s  % x\n", label, trimFrame(frame))
}

// trimFrame drops trailing zero bytes but keeps the header and checksum.
func trimFrame(frame []byte) []byte {
	end := len(frame)
	for end > 10 && frame[end-1] == 0 {
		end--
	}
	return frame[:end]
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gmmkctl:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	g := &globals{}
	fs := g.flagSet("gmmkctl")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Print(usage)
			return nil
		}
		return fmt.Errorf("%w (run \"gmmkctl help\")", err)
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Print(usage)
		return nil
	}
	command, rest := rest[0], rest[1:]
	switch command {
	case "help":
		fmt.Print(usage)
		return nil
	case "devices":
		return cmdDevices(g, rest)
	case "status":
		return cmdStatus(g, rest)
	case "side":
		return cmdLight(g, []protocol.Zone{protocol.ZoneSide}, rest)
	case "keys":
		return cmdLight(g, []protocol.Zone{protocol.ZoneKeys}, rest)
	case "lights":
		return cmdLight(g, []protocol.Zone{protocol.ZoneKeys, protocol.ZoneSide}, rest)
	case "sleep":
		return cmdSleep(g, rest)
	case "log":
		return cmdLog(g, rest)
	case "effects":
		return cmdEffects()
	}
	return fmt.Errorf("unknown command %q (run \"gmmkctl help\")", command)
}

func cmdDevices(g *globals, args []string) error {
	if err := parse(g.flagSet("devices"), args); err != nil {
		return err
	}
	found, err := keyboard.Find()
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return keyboard.ErrNotFound
	}
	for _, c := range found {
		fmt.Printf("%-7s %04X:%04X  release %x  %s\n", c.Link, c.Info.VendorID, c.Info.ProductID, c.Info.Version, c.Info.Product)
		if g.verbose {
			fmt.Printf("        %s\n", c.Info.Path)
		}
	}
	return nil
}

func cmdEffects() error {
	for _, e := range protocol.Effects {
		fmt.Printf("%-11s %s\n", e.Name, e.Label)
	}
	return nil
}

var layerNames = []string{"Base", "Fn", "Fn2"}

func layerName(i int) string {
	if i >= 0 && i < len(layerNames) {
		return layerNames[i]
	}
	return fmt.Sprintf("%d", i)
}

func fmtSeconds(sec uint16) string {
	switch {
	case sec%3600 == 0:
		return fmt.Sprintf("%d h", sec/3600)
	case sec%60 == 0:
		return fmt.Sprintf("%d min", sec/60)
	}
	return fmt.Sprintf("%d s", sec)
}

func fmtSleep(sec uint16) string {
	switch sec {
	case protocol.SleepNever:
		return "0 (CORE off)"
	case protocol.DeepSleepMax:
		return "max (65535)"
	}
	return fmtSeconds(sec)
}

func fmtDeep(sec uint16) string {
	switch sec {
	case protocol.DeepSleepMax:
		return "CORE default (65535, effect unverified)"
	case 0:
		return "0 (raw)"
	}
	return fmtSeconds(sec)
}

func printSleep(title string, t protocol.SleepTimers) {
	fmt.Println(title)
	fmt.Printf("  %-10s %-18s %s\n", "link", "idle setting", "deep setting")
	row := func(name string, l protocol.LinkTimers) {
		fmt.Printf("  %-10s %-18s %s\n", name, fmtSleep(l.Sleep), fmtDeep(l.DeepSleep))
	}
	row("2.4 GHz", t.Wireless)
	row("Bluetooth", t.Bluetooth)
	row("USB cable", t.USB)
	fmt.Println("  USB fields may be padding. Deep settings have no confirmed effect.")
}

func cmdStatus(g *globals, args []string) error {
	fs := g.flagSet("status")
	asJSON := fs.Bool("json", false, "")
	if err := parse(fs, args); err != nil {
		return err
	}
	kb, err := g.open()
	if err != nil {
		return err
	}
	defer kb.Close()
	s, err := kb.Status()
	if err != nil {
		return err
	}
	if *asJSON {
		out := json.NewEncoder(os.Stdout)
		out.SetIndent("", "  ")
		if s.DongleBattery != nil {
			// Over the dongle nothing else was read; leave the unread fields out.
			return out.Encode(struct {
				Link          keyboard.Link
				Product       string
				USBID         string
				DongleBattery *protocol.DongleBattery
			}{s.Link, s.Product, s.USBID, s.DongleBattery})
		}
		return out.Encode(s)
	}
	fmt.Printf("Keyboard   %s (%s, via %s)\n", s.Product, s.USBID, s.Link)
	if b := s.DongleBattery; b != nil {
		if b.Linked() && b.Level > 0 {
			fmt.Printf("Battery    %d%%  (raw % x; provisional decode)\n", b.Level, b.Raw[:])
		} else {
			fmt.Printf("Battery    unavailable (raw % x; no live estimate)\n", b.Raw[:])
		}
		fmt.Println("Firmware, profile and sleep timers can only be read over the cable.")
		return nil
	}
	fmt.Printf("Firmware   %s\n", s.Firmware)
	fmt.Printf("Profile    %d, layer %s\n", s.Profile.Profile+1, layerName(s.Profile.Layer))
	fmt.Printf("Battery    raw % x  (unconfirmed decode: %d%%, %s)\n", s.Battery.Raw[:], s.Battery.Level, s.Battery.State)
	printSleep("Sleep timers", s.Sleep)
	return nil
}

func cmdLight(g *globals, zones []protocol.Zone, args []string) error {
	power := ""
	if len(args) > 0 && (args[0] == "on" || args[0] == "off") {
		power, args = args[0], args[1:]
	}
	fs := g.flagSet("light")
	effect := fs.String("effect", "", "")
	color := fs.String("color", "", "")
	brightness := fs.Int("brightness", 0, "")
	speed := fs.Int("speed", 0, "")
	if err := parse(fs, args); err != nil {
		return err
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })

	st := loadState()
	if power == "" && !given["effect"] && !given["color"] && !given["brightness"] && !given["speed"] {
		for _, z := range zones {
			fmt.Printf("%s, as last set by gmmkctl: %s\n", z, st.zone(z).describe())
		}
		fmt.Println("Nothing sent. Add on, off, or a flag such as --brightness 30.")
		return nil
	}

	// Validate everything before touching the keyboard.
	if given["brightness"] && (*brightness < 0 || *brightness > 100) {
		return fmt.Errorf("--brightness %d: want 0 to 100", *brightness)
	}
	if given["speed"] && (*speed < 0 || *speed > 100) {
		return fmt.Errorf("--speed %d: want 0 to 100", *speed)
	}
	effectName := strings.ToLower(*effect)
	if given["effect"] {
		if _, ok := protocol.EffectByName(effectName); !ok {
			return fmt.Errorf("unknown effect %q (see: gmmkctl effects)", *effect)
		}
	}
	rainbow := strings.EqualFold(*color, "rainbow")
	hexColor := ""
	if given["color"] && !rainbow {
		r, gr, b, err := parseColor(*color)
		if err != nil {
			return err
		}
		hexColor = fmt.Sprintf("%02x%02x%02x", r, gr, b)
	}

	for _, z := range zones {
		zs := st.zone(z)
		zs.On = power != "off" && effectName != "off"
		if given["effect"] && effectName != "off" {
			zs.Effect = effectName
		}
		if zs.Effect == "" || zs.Effect == "off" {
			zs.Effect = "static"
		}
		if given["color"] {
			zs.Rainbow = rainbow
			if !rainbow {
				zs.Color = hexColor
			}
		}
		if given["brightness"] {
			zs.Brightness = *brightness
		}
		if given["speed"] {
			zs.Speed = *speed
		}
	}

	kb, err := g.open()
	if err != nil {
		return err
	}
	defer kb.Close()
	for _, z := range zones {
		zs := st.zone(z)
		l, err := zs.lighting()
		if err != nil {
			return err
		}
		if err := kb.SetLight(z, l); err != nil {
			return fmt.Errorf("%s: %w", z, err)
		}
		fmt.Printf("%s: %s\n", z, zs.describe())
	}
	if g.dryRun {
		fmt.Println("Dry run: nothing was sent.")
		return nil
	}
	if err := saveState(st); err != nil {
		fmt.Fprintln(os.Stderr, "gmmkctl: could not remember this setting:", err)
	}
	return nil
}

const (
	minTimer = 60    // one minute
	maxTimer = 65534 // 0xFFFF is reserved
)

func parseTimer(flagName, value string) (uint16, error) {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("--%s %q: want a duration such as 90s, 2m or 1h", flagName, value)
	}
	sec := int(d / time.Second)
	if sec < minTimer || sec > maxTimer || d%time.Second != 0 {
		return 0, fmt.Errorf("--%s %q: want whole seconds from 60 to 65534", flagName, value)
	}
	return uint16(sec), nil
}

func cmdSleep(g *globals, args []string) error {
	fs := g.flagSet("sleep")
	idle := fs.String("idle", "", "")
	deep := fs.String("deep", "", "")
	yes := fs.Bool("yes", false, "")
	if err := parse(fs, args); err != nil {
		return err
	}
	kb, err := g.open()
	if err != nil {
		return err
	}
	defer kb.Close()

	current, err := kb.Sleep()
	if err != nil {
		return err
	}
	printSleep("Sleep timers now", current)
	if *idle == "" && *deep == "" {
		return nil
	}

	next, err := wirelessTimers(current, *idle, *deep)
	if err != nil {
		return err
	}
	if next == current {
		fmt.Println("No changes needed.")
		return nil
	}
	fmt.Println()
	printSleep("Sleep timers to write", next)
	fmt.Println()
	if args := restoreTimers(current, next); args != "" {
		fmt.Println("To restore, run gmmkctl sleep" + args)
	} else {
		fmt.Println("A single CLI command cannot restore these values. Record both links before applying.")
	}
	if coreRunning() {
		fmt.Println("Glorious CORE is running. It rewrites these timers every time it starts.")
	}

	if !g.dryRun && !*yes {
		fmt.Print("Apply? [y/N] ")
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			fmt.Println("Nothing sent.")
			return nil
		}
	}
	if !g.dryRun {
		before, err := kb.Sleep()
		if err != nil {
			return err
		}
		if before != current {
			return fmt.Errorf("timers changed during confirmation, read them again")
		}
	}
	if err := kb.SetSleep(next); err != nil {
		return err
	}
	if g.dryRun {
		fmt.Println("Dry run: nothing was sent.")
		return nil
	}
	after, err := kb.Sleep()
	if err != nil {
		return fmt.Errorf("timers were sent, but reading them back failed: %w", err)
	}
	fmt.Println()
	printSleep("Keyboard now reports", after)
	if after != next {
		return fmt.Errorf("readback differs from the requested settings")
	}
	return nil
}

// Update only requested wireless fields. The archived firmware may return
// padding for USB, and the two deep settings can legitimately differ.
func wirelessTimers(current protocol.SleepTimers, idle, deep string) (protocol.SleepTimers, error) {
	next := current
	if idle != "" {
		v := protocol.SleepNever
		if !strings.EqualFold(idle, "never") {
			n, err := parseTimer("idle", idle)
			if err != nil {
				return current, err
			}
			v = n
		}
		next.Wireless.Sleep, next.Bluetooth.Sleep = v, v
	}
	if deep != "" {
		v := protocol.DeepSleepMax
		// Keep the old "off" spelling as an alias for CORE's raw value.
		if !strings.EqualFold(deep, "core") && !strings.EqualFold(deep, "off") {
			n, err := parseTimer("deep", deep)
			if err != nil {
				return current, err
			}
			v = n
		}
		next.Wireless.DeepSleep, next.Bluetooth.DeepSleep = v, v
	}
	for _, link := range []protocol.LinkTimers{next.Bluetooth, next.Wireless} {
		if link.DeepSleep != 0 && link.DeepSleep != protocol.DeepSleepMax && link.Sleep != protocol.DeepSleepMax && link.DeepSleep <= link.Sleep {
			return current, fmt.Errorf("choose an idle timeout shorter than the experimental deep setting on both links")
		}
	}
	return next, nil
}

// Print a restore command only when replaying it would restore every field.
func restoreTimers(before, after protocol.SleepTimers) string {
	var idle, deep, args string
	if before.Wireless.Sleep != after.Wireless.Sleep || before.Bluetooth.Sleep != after.Bluetooth.Sleep {
		idle = fmt.Sprintf("%ds", before.Wireless.Sleep)
		if before.Wireless.Sleep == protocol.SleepNever {
			idle = "never"
		}
		args += " --idle " + idle
	}
	if before.Wireless.DeepSleep != after.Wireless.DeepSleep || before.Bluetooth.DeepSleep != after.Bluetooth.DeepSleep {
		deep = fmt.Sprintf("%ds", before.Wireless.DeepSleep)
		if before.Wireless.DeepSleep == protocol.DeepSleepMax {
			deep = "core"
		}
		args += " --deep " + deep
	}
	if restored, err := wirelessTimers(after, idle, deep); err != nil || restored != before {
		return ""
	}
	return args
}

// coreRunning reports whether the vendor software is running (Windows only).
func coreRunning() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	out, err := exec.Command(filepath.Join(root, "System32", "tasklist.exe"), "/FI", "IMAGENAME eq Glorious Core.exe", "/NH", "/FO", "CSV").Output()
	return err == nil && strings.Contains(strings.ToLower(string(out)), "glorious core.exe")
}
