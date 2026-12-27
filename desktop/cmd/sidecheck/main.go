// Command sidecheck tests side lighting without saving its patterns.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/protocol"
)

type board interface {
	ActiveProfile() (protocol.Profile, error)
	SetLight(protocol.Zone, protocol.Lighting) error
	SetOverlay(protocol.Overlay) error
}

type step struct {
	label  string
	lights protocol.Overlay
}

type plan struct {
	steps           []step
	hold, finalHold time.Duration
	// When set, leave the key preset untouched for the whole test.
	sideOnly *protocol.Lighting
}

// Exercise the editor's individual colour commands on a temporary copy.
// The visible bar fills from the top as each new colour is added.
func colours(saved domain.State) (plan, error) {
	palette := [...]string{
		"#FF0000", "#0080FF", "#FFFF00", "#9900FF", "#00FF00",
		"#FF0080", "#00FFFF", "#FF7000", "#0000FF", "#FFFFFF",
		"#99FF00", "#FF00FF", "#00FF99", "#FF4040", "#5000FF",
		"#FFBB00", "#00BBFF", "#FF0040", "#66FFBB", "#C080FF",
	}
	st := saved.Copy()
	clear(st.Sides)
	codes := data.Codes()
	var err error
	st, err = st.Apply(domain.Command{Zone: 1, Action: domain.Brightness, Value: 100}, codes)
	if err != nil {
		return plan{}, err
	}
	for _, code := range domain.SideCodes {
		st, err = st.Apply(domain.Command{Zone: 1, Code: code, Action: domain.Colour, Text: "#000000"}, codes)
		if err != nil {
			return plan{}, err
		}
	}
	preset := data.SidePreset(st)
	p := plan{hold: time.Second, finalHold: 25 * time.Second, sideOnly: &preset}
	for i, code := range domain.SideCodes {
		st, err = st.Apply(domain.Command{Zone: 1, Code: code, Action: domain.Colour, Text: palette[i]}, codes)
		if err != nil {
			return plan{}, err
		}
		p.steps = append(p.steps, step{fmt.Sprintf("%2d/20 | %s %s", i+1, code, palette[i]), data.Overlay(st)})
	}
	return p, nil
}

func alternating(saved domain.State) (plan, error) {
	st := saved.Copy()
	clear(st.Sides)
	codes := data.Codes()
	st, err := st.Apply(domain.Command{Zone: 1, Action: domain.Brightness, Value: 100}, codes)
	if err != nil {
		return plan{}, err
	}
	preset := data.SidePreset(st)
	p := plan{hold: 18 * time.Second, sideOnly: &preset}
	for n, pair := range [][2]string{{"#FF0000", "#0000FF"}, {"#00FF00", "#000000"}, {"#000000", "#00FF00"}} {
		for i, code := range domain.SideCodes {
			st, err = st.Apply(domain.Command{Zone: 1, Code: code, Action: domain.Colour, Text: pair[i%2]}, codes)
			if err != nil {
				return plan{}, err
			}
		}
		p.steps = append(p.steps, step{fmt.Sprintf("%d/3 | odd %s, even %s", n+1, pair[0], pair[1]), data.Overlay(st)})
	}
	return p, nil
}

func patterns(saved domain.State) []step {
	base := data.Overlay(saved)
	base.Side = protocol.Pixel{}
	red := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 0, 0}}
	green := protocol.Pixel{Enabled: true, RGB: [3]byte{0, 255, 0}}
	white := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 255, 255}}
	magenta := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 0, 255}}
	cyan := protocol.Pixel{Enabled: true, RGB: [3]byte{0, 255, 255}}
	dark := protocol.Pixel{Enabled: true}
	var steps []step
	add := func(label string, esc protocol.Pixel, slots func(int) protocol.Pixel) {
		o := base
		o.Keys[0] = esc
		for i := range o.SideSlots {
			o.SideSlots[i] = slots(i)
		}
		steps = append(steps, step{label, o})
	}
	add("Esc white | baseline blue", white, func(int) protocol.Pixel { return protocol.Pixel{} })
	add("Esc red | all red", red, func(int) protocol.Pixel { return red })
	add("Esc green | red / green halves", green, func(i int) protocol.Pixel {
		if i < 15 {
			return red
		}
		return green
	})
	add("Esc magenta | green / red halves", magenta, func(i int) protocol.Pixel {
		if i < 15 {
			return green
		}
		return red
	})
	add("Esc cyan | 30 different colours", cyan, func(i int) protocol.Pixel {
		t := byte(51 * (i % 5))
		wheel := [6][3]byte{{255, t, 0}, {255 - t, 255, 0}, {0, 255, t}, {0, 255 - t, 255}, {t, 0, 255}, {255, 0, 255 - t}}
		return protocol.Pixel{Enabled: true, RGB: wheel[i/5]}
	})
	for _, slot := range []int{0, 29} {
		add(fmt.Sprintf("Esc white | only slot %d white, others black", 128+slot), white, func(i int) protocol.Pixel {
			if i == slot {
				return white
			}
			return dark
		})
	}
	return steps
}

// Use distinct physical cues for the two endpoints. Then compare a neighbour,
// CORE's stride of three, and the rest of the strip against the first entry.
func locatePatterns(saved domain.State) []step {
	base := data.Overlay(saved)
	clear(base.SideSlots[:])
	base.Side = protocol.Pixel{Enabled: true}
	white := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 255, 255}}
	red := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 0, 0}}
	green := protocol.Pixel{Enabled: true, RGB: [3]byte{0, 255, 0}}
	steps := make([]step, 8)
	for i := range steps {
		o := base
		for idx, key := range protocol.ANSI75() {
			if key.Code == fmt.Sprintf("Digit%d", i+1) {
				o.Keys[idx] = white
			}
		}
		var label string
		switch i {
		case 0, 1:
			slot := i * (protocol.SideSlotCount - 1)
			o.SideSlots[slot] = white
			label = fmt.Sprintf("only %d white", 128+slot)
		default:
			a, b := red, green
			if i%2 != 0 {
				a, b = b, a
			}
			o.SideSlots[0] = a
			if i < 6 {
				other := 1
				if i >= 4 {
					other = 3
				}
				o.SideSlots[other] = b
				label = fmt.Sprintf("128 and %d", 128+other)
			} else {
				o.Side = b
				label = "128 and all other slots"
			}
			if i%2 == 0 {
				label += " red / green"
			} else {
				label += " green / red"
			}
		}
		steps[i] = step{fmt.Sprintf("Key %d | %s", i+1, label), o}
	}
	return steps
}

// Observed on the GMMK 3 PRO HE 75 Wireless ANSI with LEDv104. Count from
// the top of each bar. Labels never change the order or skip a host slot.
func observedPosition(i int) string {
	switch {
	case i < 10:
		return fmt.Sprintf("left %d/10", i+1)
	case i < 20:
		return fmt.Sprintf("right %d/10", i-9)
	default:
		return "no visible bar light"
	}
}

// A dark key field reduces spill and leaves the markers unambiguous.
func sweepPatterns(saved domain.State) []step {
	base := data.Overlay(saved)
	clear(base.SideSlots[:])
	dark := protocol.Pixel{Enabled: true}
	white := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 255, 255}}
	amber := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 100, 0}}
	base.Side = dark
	for i := range base.Keys {
		base.Keys[i] = dark
	}
	steps := make([]step, protocol.SideSlotCount)
	for i := range steps {
		o := base
		o.SideSlots[i] = white
		group, digit := fmt.Sprintf("F%d", 1+i/10), (i+1)%10
		number := fmt.Sprintf("Digit%d", digit)
		for index, key := range protocol.ANSI75() {
			switch key.Code {
			case group:
				o.Keys[index] = amber
			case number:
				o.Keys[index] = white
			}
		}
		label := fmt.Sprintf("%s + %d | only %d white | LEDv104 reference: %s", group, digit, 128+i, observedPosition(i))
		steps[i] = step{label, o}
	}
	return steps
}

func verifyProfile(k board, profile int) error {
	p, err := k.ActiveProfile()
	if err != nil {
		return err
	}
	if p.Profile != profile {
		return fmt.Errorf("profile changed to %d, refusing further writes", p.Profile+1)
	}
	return nil
}

func restore(k board, profile int, saved domain.State, restoreKeys bool) error {
	if err := verifyProfile(k, profile); err != nil {
		return err
	}
	// Attempt all changed parts even if one transfer fails.
	var keys error
	if restoreKeys {
		keys = k.SetLight(protocol.ZoneKeys, data.Zone(saved.Zones[0]))
	}
	return errors.Join(keys,
		k.SetLight(protocol.ZoneSide, data.SidePreset(saved)), k.SetOverlay(data.Overlay(saved)))
}

func test(ctx context.Context, k board, profile int, saved domain.State, p plan) (err error) {
	if err = verifyProfile(k, profile); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	defer func() {
		if e := restore(k, profile, saved, p.sideOnly == nil); e != nil {
			err = errors.Join(err, fmt.Errorf("restoration failed: %w", e))
		} else {
			fmt.Println(time.Now().Format("15:04:05"), "Saved lighting sent again on profile", profile+1)
		}
	}()
	if p.sideOnly != nil {
		if err = k.SetLight(protocol.ZoneSide, *p.sideOnly); err != nil {
			return err
		}
	} else {
		// Static on both zones rules out a key Wave reaching the bars.
		blue := protocol.Lighting{Effect: protocol.EffectStatic, Speed: 50, Brightness: 50, B: 255}
		for _, z := range []protocol.Zone{protocol.ZoneKeys, protocol.ZoneSide} {
			if err = k.SetLight(z, blue); err != nil {
				return err
			}
		}
	}
	for i, s := range p.steps {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = verifyProfile(k, profile); err != nil {
			return err
		}
		if err = k.SetOverlay(s.lights); err != nil {
			return err
		}
		fmt.Println(time.Now().Format("15:04:05"), s.label)
		hold := p.hold
		if i == len(p.steps)-1 && p.finalHold > 0 {
			hold = p.finalHold
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(hold):
		}
	}
	return nil
}

func load(path string, profile int) (domain.State, error) {
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=ro"}
	if filepath.VolumeName(path) != "" {
		uri.Path = "/" + uri.Path
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return domain.State{}, err
	}
	defer db.Close()
	return (data.Store{DB: db}).ConfirmedLighting(profile)
}

func run() error {
	usb := flag.Bool("usb", false, "run the timed lighting test over USB")
	profile := flag.Int("profile", 0, "expected active profile (1-3)")
	locate := flag.Bool("locate", false, "use number keys 1-8 to identify individual spots and pairs")
	sweep := flag.Bool("sweep", false, "test each side slot alone, marked by F1-F3 and 1-0")
	multi := flag.Bool("colours", false, "fill the 20 mapped LEDs one at a time with distinct colours")
	alternate := flag.Bool("alternate", false, "alternate red/blue, green/off and off/green on both bars")
	flag.Parse()
	sequence := patterns
	hold := 7 * time.Second
	selected := 0
	for _, option := range []bool{*locate, *sweep, *multi, *alternate} {
		if option {
			selected++
		}
	}
	if selected > 1 {
		return errors.New("choose only one of -locate, -sweep, -colours and -alternate")
	}
	if *locate {
		sequence = locatePatterns
	}
	if *sweep {
		sequence = sweepPatterns
		hold = 2 * time.Second
	}
	if flag.NArg() != 0 {
		return errors.New("unexpected argument")
	}
	prepare := func(st domain.State) (plan, error) {
		if *alternate {
			return alternating(st)
		}
		if *multi {
			return colours(st)
		}
		return plan{steps: sequence(st), hold: hold}, nil
	}
	if !*usb {
		fmt.Println("Offline preview. No hardware access.")
		pattern, err := prepare(domain.Default())
		if err != nil {
			return err
		}
		for _, s := range pattern.steps {
			fmt.Println(s.label)
		}
		return nil
	}
	if *profile < 1 || *profile > 3 {
		return errors.New("specify the expected -profile 1..3")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	k, p, err := (&platform.Device{}).Cable()
	if err != nil {
		return err
	}
	defer k.Close()
	if p+1 != *profile {
		return fmt.Errorf("expected profile %d, found %d", *profile, p+1)
	}
	v, err := k.LEDVersion()
	if err != nil {
		return err
	}
	path, err := platform.DatabasePath()
	if err != nil {
		return err
	}
	saved, err := load(path, p)
	if err != nil {
		return fmt.Errorf("cannot establish restore state: %w", err)
	}
	fmt.Printf("Profile %d, %s, %s keys, side enabled=%t, %d saved keys\n", p+1, v, saved.Zones[0].FX, !saved.SideMasked(), len(saved.Keys))
	pattern, err := prepare(saved)
	if err != nil {
		return err
	}
	return test(ctx, k, p, saved, pattern)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
