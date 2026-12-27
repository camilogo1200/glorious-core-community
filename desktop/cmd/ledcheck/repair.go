package main

import (
	"fmt"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
)

// Run the same one-time repair as a desktop launch without opening a second window.
func repairOverlay() error {
	bus := &platform.Device{}
	p, err := bus.Profile()
	if err != nil {
		return err
	}
	path, err := platform.DatabasePath()
	if err != nil {
		return err
	}
	db, err := platform.Open(path)
	if err != nil {
		return err
	}
	defer db.Close()
	s, err := domain.New(domain.Ports{Store: data.Store{DB: db}, Device: data.USB{Bus: bus}, Profiles: bus, Observations: data.Store{DB: db}}, data.Codes(), p, true)
	if err != nil {
		return err
	}
	s.Close() // flush the queued repair, if any
	status := s.Status()
	switch status.Phase {
	case "loaded":
		fmt.Printf("Profile %d: no matching legacy overlay, no lighting writes.\n", p+1)
	case "sent":
		fmt.Printf("Profile %d: 12 overlay reports sent, no preset writes.\n", p+1)
		for _, code := range data.Codes() {
			if key, saved := s.State().Keys[code]; saved && !key.On {
				fmt.Println(code, "released to", s.State().Zones[0].FX)
			}
		}
	default:
		return fmt.Errorf("repair %s: %s", status.Phase, status.Error)
	}
	return nil
}
