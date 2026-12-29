package platform

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"

	"gmmkctl/hid"
	"gmmkctl/keyboard"
)

// Target never leaves the backend. The UI gets only an opaque selection ID.
type Target struct {
	ID, Cable, Receiver string
	PreloadCaps         bool
	Mouse               string
	Link                string
	Level               *int
	Independent         bool // A receiver known to belong to another keyboard.
}

func (t Target) path(link keyboard.Link) string {
	if link == keyboard.LinkCable {
		return t.Cable
	}
	return t.Receiver
}

func endpointID(path string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(path)))
	return fmt.Sprintf("%x", sum[:12])
}

// One Windows HID collection can advertise several functions. Only count
// actual pointing devices, never the keyboard's mouse or media interfaces.
func pointingDevice(i hid.Info) bool {
	if i.UsagePage != 1 || i.Usage != 2 || i.Path == "" {
		return false
	}
	if i.VendorID == 0x3794 && (i.ProductID == 0xb315 || i.ProductID == 0xb316) {
		return false
	}
	s := strings.ToLower(i.Product)
	for _, skip := range []string{"keyboard", "touchpad", "virtual", "gmmk", "trackpad", "controller"} {
		if strings.Contains(s, skip) {
			return false
		}
	}
	// A pointer can report just a model name (e.g. MX Master).
	return i.VendorID != 0 && strings.TrimSpace(s) != ""
}

func Inventory() ([]hid.Info, error) { return hid.Enumerate() }

// An attached receiver can reply with the last charge even after power-off.
// Only advertise a wireless keyboard when the radio link is live.
func ReceiverLevel(path string) *int {
	kb, e := keyboard.OpenPath(keyboard.LinkDongle, path)
	if e != nil {
		return nil
	}
	defer kb.Close()
	b, e := kb.DongleBattery()
	if e != nil || !b.Linked() || b.Level <= 0 || b.Level > 100 {
		return nil
	}
	return &b.Level
}

func Targets(all []hid.Info, separate bool, level func(string) *int) ([]Target, bool) {
	var cables, receivers []keyboard.Candidate
	seen := map[string]bool{}
	for _, c := range keyboard.Candidates(all) {
		if c.Info.Path == "" || seen[c.Info.Path] {
			continue
		}
		seen[c.Info.Path] = true
		if c.Link == keyboard.LinkCable {
			cables = append(cables, c)
		} else {
			receivers = append(receivers, c)
		}
	}
	var out []Target
	for _, c := range cables {
		out = append(out, Target{ID: endpointID(c.Info.Path), Cable: c.Info.Path, Link: "USB cable", PreloadCaps: c.SupportsCapsPreload()})
	}
	// This board commonly reports no serial on either transport. When there
	// is exactly one of each, let the user disambiguate two physical units.
	ambiguous := len(cables) == 1 && len(receivers) == 1 && (cables[0].Info.Serial == "" || receivers[0].Info.Serial == "")
	for _, r := range receivers {
		path := r.Info.Path
		paired := -1
		for j, c := range cables {
			if out[j].Receiver == "" && (ambiguous && !separate || c.Info.Serial != "" && c.Info.Serial == r.Info.Serial) {
				paired = j
				break
			}
		}
		value := level(path)
		if paired >= 0 {
			out[paired].Receiver = path
			out[paired].Level = value
			continue
		}
		if value != nil {
			out = append(out, Target{ID: endpointID(path), Receiver: path, Link: "2.4 GHz", Level: value, Independent: separate || len(cables) > 0})
		}
	}
	for _, i := range all {
		if !pointingDevice(i) {
			continue
		}
		// Composite USB mice may expose multiple top-level pointer collections.
		parts := strings.Split(strings.ToLower(i.Path), "#")
		if len(parts) >= 3 {
			parts[1], _, _ = strings.Cut(parts[1], "&col")
			if j := strings.LastIndexByte(parts[2], '&'); j > 0 {
				parts[2] = parts[2][:j]
			}
		}
		id := endpointID(strings.Join(parts, "#"))
		if seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(i.Product)
		link := "USB cable"
		lower := strings.ToLower(name)
		switch {
		case strings.Contains(lower, "bluetooth") || strings.Contains(strings.ToLower(i.Path), "bth"):
			link = "Bluetooth"
		case strings.Contains(lower, "receiver") || strings.Contains(lower, "dongle"):
			link = "USB receiver"
		case strings.Contains(lower, "wireless"):
			link = "Wireless"
		}
		out = append(out, Target{ID: id, Mouse: name, Link: link})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Mouse == "") != (b.Mouse == "") {
			return a.Mouse == ""
		}
		if (a.Cable == "") != (b.Cable == "") {
			return a.Cable != ""
		}
		return a.ID < b.ID
	})
	return out, ambiguous
}
