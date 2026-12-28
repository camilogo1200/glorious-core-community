// Command uitest connects the browser test to the production Wails adapters
// through a JSON line protocol. Only the device is simulated, never opened.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	batterydata "gmmkctl/desktop/features/battery/data"
	battery "gmmkctl/desktop/features/battery/domain"
	batteryui "gmmkctl/desktop/features/battery/ui"
	devdata "gmmkctl/desktop/features/device/data"
	devdomain "gmmkctl/desktop/features/device/domain"
	devui "gmmkctl/desktop/features/device/ui"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/features/lighting/ui"
	"gmmkctl/desktop/platform"
)

type device struct{}

func (device) Simulate(domain.State, domain.Changes) error { return nil }

type testHW struct{ timers devdomain.Schedule }

func (h *testHW) Inspect() (devdomain.Info, error) {
	copy := h.timers
	return devdomain.Info{Cable: true, Receiver: true, Firmware: "KBv104", LED: "LEDv104", USBID: "3794:B315", ReceiverID: "3794:B316", ReceiverFirmware: "V106", Profile: 1, Timers: &copy}, nil
}
func (h *testHW) Change(before, after devdomain.Schedule) error {
	if h.timers != before {
		return fmt.Errorf("stale timers")
	}
	h.timers = after
	return nil
}

func (device) Profile() (int, error)                              { return 0, nil }
func (device) Send(_ int, _ domain.State, _ domain.Changes) error { return nil }

type request struct {
	Method string
	Args   []json.RawMessage
}
type session struct {
	device  *devui.Controller
	store   data.Store
	engine  *domain.Service
	lights  *ui.Controller
	battery *batteryui.Controller
}

func (s *session) close() {
	if s.engine != nil {
		s.engine.Close()
		s.engine = nil
	}
}
func (s *session) call(r request) (any, error) {
	const lights = "gmmkctl/desktop/features/lighting/ui.Controller."
	const devices = "gmmkctl/desktop/features/device/ui.Controller."
	const power = "gmmkctl/desktop/features/battery/ui.Controller."
	switch r.Method {
	case devices + "Settings":
		return s.device.Settings(), nil
	case devices + "Frames":
		return s.device.Frames(), nil
	case devices + "ClearFrames":
		s.device.ClearFrames()
		return nil, nil
	case devices + "Inspect":
		return s.device.Inspect()
	case devices + "Configure":
		var p devdomain.Preferences
		if err := json.Unmarshal(r.Args[0], &p); err != nil {
			return nil, err
		}
		return nil, s.device.Configure(p)
	case devices + "EditTimer":
		var link int
		var deep bool
		var seconds uint16
		for i, dst := range []any{&link, &deep, &seconds} {
			if err := json.Unmarshal(r.Args[i], dst); err != nil {
				return nil, err
			}
		}
		return s.device.EditTimer(link, deep, seconds)
	case devices + "SetWirelessIdle":
		return s.device.SetWirelessIdle()
	case devices + "Restore":
		return s.device.Restore()
	case power + "Current":
		return s.battery.Current()
	case power + "Refresh":
		return nil, s.battery.Refresh()
	case power + "ClearHistory":
		return nil, s.battery.ClearHistory()
	case power + "Preferences":
		var p battery.Options
		if err := json.Unmarshal(r.Args[0], &p); err != nil {
			return nil, err
		}
		return nil, s.battery.Preferences(p)
	case lights + "DryRun", lights + "EnableCapsKey":
		var enabled bool
		if err := json.Unmarshal(r.Args[0], &enabled); err != nil {
			return nil, err
		}
		if r.Method == lights+"EnableCapsKey" {
			return s.lights.EnableCapsKey(enabled)
		}
		return s.lights.DryRun(enabled)
	case lights + "Startup":
		s.close()
		// Inject the browser's fixture as an existing on-disk profile.
		var repair bool
		if err := json.Unmarshal(r.Args[1], &repair); err != nil {
			return nil, err
		}
		var sent any
		if repair {
			sent = string(r.Args[0])
		}
		if _, err := s.store.DB.Exec("INSERT OR REPLACE INTO lighting(profile,desired,sent,changed) VALUES(0,?,?,0)", string(r.Args[0]), sent); err != nil {
			return nil, err
		}
		engine, err := domain.New(domain.Ports{Store: s.store, Device: device{}, Profiles: device{}, Observations: s.store}, data.Codes(), 0, true)
		if err != nil {
			return nil, err
		}
		s.engine = engine
		s.lights = ui.New(engine, data.Codes(), false)
		return s.lights.Startup(), nil
	case lights + "Edit":
		var edit ui.Edit
		if err := json.Unmarshal(r.Args[0], &edit); err != nil {
			return nil, err
		}
		return s.lights.Edit(edit)
	case lights + "SetWavePeriod":
		var timing [2]int
		for i := range timing {
			if err := json.Unmarshal(r.Args[i], &timing[i]); err != nil {
				return nil, err
			}
		}
		return nil, s.lights.SetWavePeriod(timing[0], timing[1])
	case lights + "Status":
		return s.lights.Status(), nil
	case lights + "Reapply":
		return s.lights.Reapply()
	case lights + "Trial":
		var t ui.Trial
		if err := json.Unmarshal(r.Args[0], &t); err != nil {
			return nil, err
		}
		return nil, s.lights.Trial(t)
	case lights + "Observe":
		var args [2]string
		for i := range args {
			if err := json.Unmarshal(r.Args[i], &args[i]); err != nil {
				return nil, err
			}
		}
		return nil, s.lights.Observe(args[0], args[1])
	case lights + "EndTrial":
		return nil, s.lights.EndTrial()
	case "gmmkctl/desktop/features/battery/ui.Controller.History":
		var before int64
		if err := json.Unmarshal(r.Args[0], &before); err != nil {
			return nil, err
		}
		return s.battery.History(before)
	}
	return nil, fmt.Errorf("unknown method %q", r.Method)
}
func main() {
	db, err := platform.Open(":memory:")
	if err != nil {
		panic(err)
	}
	defer db.Close()
	readings := batterydata.Store{DB: db}
	for i, age := range []int64{60000, 90000, 300000} {
		v := []int{0, 74, 75}[i]
		if err := readings.Record(battery.Sample{At: time.Now().UnixMilli() - age, Link: "dongle", Level: &v, Raw: fmt.Sprintf("01 %02x", v)}); err != nil {
			panic(err)
		}
	}
	manager, err := devdomain.New(&testHW{devdomain.Schedule{{Idle: 300, Deep: 65535}, {Idle: 600, Deep: 3600}, {Idle: 0, Deep: 65535}}}, devdata.Store{DB: db}, devdata.Log{Activity: &platform.Activity{}})
	if err != nil {
		panic(err)
	}
	s := &session{device: devui.New(manager), store: data.Store{DB: db}, battery: batteryui.New(&battery.Monitor{Service: battery.Service{Store: readings}, Prefs: readings})}
	defer s.close()
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var r request
		if e := dec.Decode(&r); e != nil {
			if e != io.EOF {
				panic(e)
			}
			return
		}
		value, e := s.call(r)
		msg := ""
		if e != nil {
			msg = e.Error()
		}
		if err := enc.Encode(struct {
			Value any
			Error string
		}{value, msg}); err != nil {
			panic(err)
		}
	}
}
