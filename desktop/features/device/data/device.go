package data

import (
	"database/sql"
	"fmt"
	"gmmkctl/desktop/features/device/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/keyboard"
	"gmmkctl/protocol"
)

type Store struct{ DB *sql.DB }

func (s Store) Load() (domain.Preferences, error) {
	p := domain.Preferences{Log: true}
	e := platform.LoadPreference(s.DB, "device", &p)
	return p, e
}
func (s Store) Save(p domain.Preferences) error { return platform.SavePreference(s.DB, "device", p) }

type Hardware struct {
	Bus     *platform.Device
	Profile int
	Dry     func() bool
}
type Log struct{ *platform.Activity }

func (l Log) Frames() []domain.Frame {
	frames := l.Activity.Frames()
	out := make([]domain.Frame, len(frames))
	for i, f := range frames {
		out[i] = domain.Frame(f)
	}
	return out
}
func fromTimers(t protocol.SleepTimers) domain.Schedule {
	return domain.Schedule{{Idle: t.Wireless.Sleep, Deep: t.Wireless.DeepSleep}, {Idle: t.Bluetooth.Sleep, Deep: t.Bluetooth.DeepSleep}, {Idle: t.USB.Sleep, Deep: t.USB.DeepSleep}}
}
func toTimers(t domain.Schedule) protocol.SleepTimers {
	pair := func(x domain.Timers) protocol.LinkTimers {
		return protocol.LinkTimers{Sleep: x.Idle, DeepSleep: x.Deep}
	}
	return protocol.SleepTimers{Wireless: pair(t[0]), Bluetooth: pair(t[1]), USB: pair(t[2])}
}
func (h Hardware) Inspect() (domain.Info, error) {
	var v domain.Info
	if h.Bus.Offline {
		v.Warning = "Preview only. USB access is disabled."
		return v, nil
	}
	h.Bus.Mu.Lock()
	defer h.Bus.Mu.Unlock()
	list, e := h.Bus.Channels()
	if e != nil {
		return v, e
	}
	for _, d := range list {
		id := fmt.Sprintf("%04X:%04X", d.Info.VendorID, d.Info.ProductID)
		if d.Link == keyboard.LinkCable {
			v.Cable = true
			v.USBID = id
		} else {
			v.Receiver = true
			v.ReceiverID = id
		}
	}
	if v.Receiver {
		if k, err := h.Bus.Open(keyboard.LinkDongle); err == nil {
			k.Trace = h.Bus.Activity.Trace("2.4 GHz")
			if version, e := k.ReceiverVersion(); e == nil {
				v.ReceiverFirmware = version
			}
			k.Close()
		}
	}
	if !v.Cable {
		v.Warning = "Connect one supported keyboard in cable mode for firmware and sleep timers."
		return v, nil
	}
	k, profile, e := h.Bus.Cable()
	if e != nil {
		v.Warning = e.Error()
		return v, nil
	}
	defer k.Close()
	st, e := k.Status()
	if e != nil {
		v.Warning = e.Error()
		return v, nil
	}
	v.Profile = st.Profile.Profile + 1
	v.Layer = st.Profile.Layer
	v.Firmware = st.Firmware
	v.LED, _ = k.LEDVersion()
	if profile != h.Profile || st.Profile.Profile != h.Profile {
		v.Warning = "Profile changed. Reopen the app before editing."
		return v, nil
	}
	timers := fromTimers(st.Sleep)
	v.Timers = &timers
	return v, nil
}
func (h Hardware) Change(before, after domain.Schedule) error {
	if h.Dry != nil && h.Dry() {
		return fmt.Errorf("leave dry run to change timers")
	}
	h.Bus.Mu.Lock()
	defer h.Bus.Mu.Unlock()
	k, p, e := h.Bus.Cable()
	if e != nil {
		return e
	}
	defer k.Close()
	if p != h.Profile {
		return fmt.Errorf("profile changed, reopen the app")
	}
	current, e := k.Sleep()
	if e != nil {
		return e
	}
	if current != toTimers(before) {
		return fmt.Errorf("timers changed on the keyboard, refresh before editing")
	}
	if e = k.SetSleep(toTimers(after)); e != nil {
		return e
	}
	v, e := k.Sleep()
	if e != nil || v != toTimers(after) {
		return fmt.Errorf("could not verify timers, refresh to read the device")
	}
	return nil
}
