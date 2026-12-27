// ledcheck verifies every RGB page locally by default. With -usb it runs
// the requested visible pattern. Isolated sweeps end with all lights off.
package main

import (
	"context"
	"flag"
	"fmt"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/protocol"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() (err error) {
	usb := flag.Bool("usb", false, "send to USB keyboard with explicit test selectors or -repair-overlay")
	which := flag.String("key", "", "KeyA, Escape, or all")
	pick := flag.String("rgb", "", "RRGGBB or all")
	levels := flag.Int("level", -1, "0..100 or omit for the 6 diagnostic levels")
	hold := flag.Duration("hold", 900*time.Millisecond, "time between steps")
	contrast := flag.Bool("contrast", false, "temporarily use a black backdrop at full brightness, then turn keys off")
	control := flag.Bool("control", false, "show blue before the contrast test")
	isolated := flag.Bool("isolated", false, "test all keys on black without saved overrides, showing the chosen colour for 12 seconds first and finishing dark")
	paired := flag.Bool("paired", false, "use the CORE preset sequence on keys AND bars, then turn both off")
	inspect := flag.Bool("inspect", false, "read USB profile and LED controller firmware only")
	compare := flag.String("compare", "", "compare a single Apply from the outgoing CORE log, offline only")
	profileNum := flag.Int("profile", 0, "compare with saved CORE lighting from profile 1..3, default is blue with red A")
	part := flag.String("part", "both", "compare both, preset, or overlay for a single Apply")
	repair := flag.Bool("repair-overlay", false, "repair saved legacy disabled key colours once, requires -usb")
	flag.Parse()
	if *repair {
		if !*usb || flag.NFlag() != 2 || flag.NArg() != 0 {
			return fmt.Errorf("use -usb -repair-overlay without other options")
		}
		return repairOverlay()
	}
	if *isolated && (*which != "all" || *pick == "" || *pick == "all" || *levels < 0 || *control || *paired || *inspect || *compare != "" || !*contrast) {
		return fmt.Errorf("-isolated requires -contrast -key all, one colour and one level")
	}
	if *compare == "" && (*profileNum != 0 || *part != "both") {
		return fmt.Errorf("-profile and -part require -compare")
	}
	if *compare != "" {
		if *usb || *inspect || *paired || *which != "" || *pick != "" || *levels != -1 || *contrast || *control {
			return fmt.Errorf("-compare cannot be combined with device or test options")
		}
		f, e := os.Open(*compare)
		if e != nil {
			return e
		}
		defer f.Close()
		want, e := expectedLighting(*profileNum, *part)
		if e != nil {
			return e
		}
		return compareReports(f, want)
	}
	if *inspect {
		kb, p, e := (&platform.Device{}).Cable()
		if e != nil {
			return e
		}
		defer kb.Close()
		v, e := kb.LEDVersion()
		fmt.Println("Profile", p+1, "LED firmware", v)
		return e
	}
	if *usb && (*which == "" || *pick == "") {
		return fmt.Errorf("specify -key and -rgb explicitly for USB")
	}
	codes := data.Codes()
	if *which != "" && *which != "all" {
		if !slices.Contains(codes, *which) {
			return fmt.Errorf("unknown key")
		}
		codes = []string{*which}
	}
	palette := domain.Palette
	if *pick != "" && *pick != "all" {
		palette = []string{"#" + strings.ToUpper(strings.TrimPrefix(*pick, "#"))}
	}
	steps := domain.Levels
	if *levels < -1 || *levels > 100 || *hold < 0 {
		return fmt.Errorf("invalid level or hold")
	}
	if *levels >= 0 {
		steps = []int{*levels}
	}
	if *paired && (!*usb || *contrast || *control || len(codes) != 1 || len(palette) != 1 || len(steps) != 1) {
		return fmt.Errorf("-paired requires -usb, a single key, colour and level, and no contrast/control")
	}
	base := domain.Default()
	if e := (domain.Trial{Code: codes[0], Colour: palette[0], Level: steps[0]}).State(base).Validate(data.Codes()); e != nil {
		return e
	}
	bus := &platform.Device{}
	output := data.USB{Bus: bus}
	p := 0
	if *usb {
		p, err = bus.Profile()
		if err != nil {
			return err
		}
	}
	if *usb && !*isolated {
		path, e := platform.DatabasePath()
		if e != nil {
			return e
		}
		db, e := platform.Open(path)
		if e != nil {
			return e
		}
		defer db.Close()
		base, e = (data.Store{DB: db}).Load(p)
		if e != nil {
			return e
		}
		if !base.Zones[0].On {
			return fmt.Errorf("enable key lighting before testing")
		}
	}
	mask := domain.Changes{Overlay: true}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *paired {
		// Keep the same handle from the preset through the matrix write.
		// This fixed diagnostic is intended for a keyboard initially dark.
		kb, profile, e := bus.Cable()
		if e != nil {
			return e
		}
		defer kb.Close()
		if profile != p {
			return fmt.Errorf("profile changed")
		}
		kb.Trace = func(dir string, f []byte) { fmt.Printf("%s %s % X\n", time.Now().Format("15:04:05.000"), dir, f[:10]) }
		defer func() {
			if e := kb.SetOverlay(data.Overlay(base)); e != nil {
				err = fmt.Errorf("restoring overlay: %w, earlier error: %v", e, err)
			}
			for _, zone := range []protocol.Zone{protocol.ZoneKeys, protocol.ZoneSide} {
				if e := kb.SetLight(zone, protocol.Lighting{Effect: protocol.EffectOff, Speed: 50}); e != nil {
					err = fmt.Errorf("turning %s off: %w, earlier error: %v", zone, e, err)
				}
			}
		}()
		blue := bluePreset()
		for _, zone := range []protocol.Zone{protocol.ZoneKeys, protocol.ZoneSide} {
			if e := kb.SetLight(zone, blue); e != nil {
				return e
			}
		}
		fmt.Println("Both zones blue; waiting 5 seconds")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
		st := (domain.Trial{Code: codes[0], Colour: palette[0], Level: steps[0]}).State(base)
		if e := kb.SetOverlay(data.Overlay(st)); e != nil {
			return e
		}
		fmt.Println("Individual overlay sent", codes[0], palette[0], steps[0])
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(*hold):
			return nil
		}
	}
	if *contrast && *usb {
		set := func(colour string, level int) error {
			st := domain.Default()
			st.Zones[0] = domain.Light{On: level > 0, Colour: colour, Level: level, FX: "Static", Speed: 50}
			return output.Send(p, st, domain.Changes{Keys: true, Side: *isolated && level == 0})
		}
		defer func() {
			if e := set("#000000", 0); e != nil {
				err = fmt.Errorf("turning keys off: %w", e)
			} else {
				fmt.Println("Sent keys off.")
			}
		}()
		if *isolated {
			// Use a fresh in-memory overlay. Keep the user's SQLite snapshot intact.
			dark := domain.Default()
			for i := range dark.Zones {
				dark.Zones[i].On = false
			}
			if e := output.Send(p, dark, domain.Changes{Keys: true, Side: true, Overlay: true}); e != nil {
				return e
			}
			fmt.Println("All zones off, saved overrides excluded")
			if e := set(palette[0], steps[0]); e != nil {
				return e
			}
			fmt.Println("All keys", palette[0], steps[0], "percent for 12 seconds")
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(12 * time.Second):
			}
		}
		if *control {
			if e := set("#0000FF", 20); e != nil {
				return e
			}
			fmt.Println("Blue control 20%")
			time.Sleep(5 * time.Second)
		}
		if e := set("#000000", 100); e != nil {
			return e
		}
		fmt.Println("Black base at 100%")
	}
	sent := false
	defer func() {
		if !sent {
			return
		}
		if e := output.Send(p, base, mask); e != nil {
			err = fmt.Errorf("restoring overlay: %w (test error %v)", e, err)
		} else if *isolated {
			fmt.Println("Test overlay cleared.")
		} else {
			fmt.Println("Saved overlay sent again.")
		}
	}()
	count := 0
	all := data.Codes()
	for _, code := range codes {
		idx := slices.Index(all, code)
		slot := protocol.ANSI75()[idx].Slot
		for _, color := range palette {
			for _, level := range steps {
				if e := ctx.Err(); e != nil {
					return e
				}
				st := (domain.Trial{Code: code, Colour: color, Level: level}).State(base)
				if err := st.Validate(all); err != nil {
					return err
				}
				overlay := data.Overlay(st)
				frames := protocol.PerKeyFrames(overlay)
				var rgb, modes []byte
				for i, f := range frames {
					if i < 9 {
						rgb = append(rgb, f[9:]...)
					} else {
						modes = append(modes, f[9:]...)
					}
				}
				if *isolated {
					for i, mode := range modes {
						if i != slot && mode != 0 {
							return fmt.Errorf("unexpected active LED slot %d", i)
						}
					}
				}
				got := overlay.Keys[idx].RGB
				if !slices.Equal(got[:], rgb[slot*3:slot*3+3]) || modes[slot] != 1 {
					return fmt.Errorf("encoding mismatch for %s", code)
				}
				if *usb || len(codes) == 1 {
					fmt.Printf("%s [%d] %s %d%% -> % X\n", code, slot, color, level, got)
				}
				if *usb {
					sent = true
					if e := output.Send(p, st, mask); e != nil {
						return e
					}
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(*hold):
					}
				}
				count++
			}
		}
	}
	fmt.Printf("Checked %d cases, %d reports. USB writes enabled: %t. Optical confirmation requires observation.\n", count, count*12, *usb)
	return nil
}
