package platform

import (
	"fmt"
	"gmmkctl/keyboard"
	"gmmkctl/protocol"
	"sync"
	"time"
)

// All feature exchanges for the process, including background reads, share
// this lock. Never hold a storage transaction while waiting for HID.
type Device struct {
	Mu       sync.Mutex
	Offline  bool
	Activity Activity
	// An editor keeps its own immutable endpoints, including while a queued
	// write drains. An absent endpoint must never fall back to another unit.
	Target *Target
	// Guarded by Mu. A reset invalidates the profile and timer snapshots
	// held by this editor. Only a fresh selection may open the board again.
	reset bool
}

func (d *Device) Channels() ([]keyboard.Candidate, error) {
	if d.Offline {
		return nil, nil
	}
	all, err := keyboard.Find()
	if err != nil || d.Target == nil {
		return all, err
	}
	var found []keyboard.Candidate
	for _, c := range all {
		if d.Target.path(c.Link) == c.Info.Path {
			found = append(found, c)
		}
	}
	return found, nil
}

func (d *Device) Open(link keyboard.Link) (*keyboard.Keyboard, error) {
	if d.reset {
		return nil, fmt.Errorf("select the keyboard again after reset")
	}
	if d.Offline {
		return nil, fmt.Errorf("preview mode")
	}
	if d.Target == nil {
		return keyboard.Open(link)
	}
	path := d.Target.path(link)
	if path == "" {
		return nil, fmt.Errorf("selected keyboard has no %s connection", link)
	}
	return keyboard.OpenPath(link, path)
}

// FactoryReset checks the selected endpoint and current profile on the same
// handle used for the write. Never fall back to the first connected board.
func (d *Device) FactoryReset(profile int, invalidate func() error) error {
	d.Mu.Lock()
	defer d.Mu.Unlock()
	if d.Offline || d.Target == nil || d.Target.Cable == "" || d.reset {
		return fmt.Errorf("select the keyboard connected by USB")
	}
	kb, active, err := d.Cable()
	if err != nil {
		return err
	}
	defer kb.Close()
	if active != profile {
		return fmt.Errorf("profile changed, select the keyboard again")
	}
	// An interrupted transfer can still reach the keyboard. Invalidate
	// old USB receipts before sending so startup won't replay an overlay.
	if err = invalidate(); err != nil {
		return fmt.Errorf("could not prepare the local profiles: %w", err)
	}
	err = kb.FactoryReset()
	// CORE's HE reset handler leaves the connection quiet for five seconds.
	time.Sleep(5 * time.Second)
	if err != nil {
		return fmt.Errorf("USB transfer failed, check the keyboard before trying again: %w", err)
	}
	d.reset = true
	return nil
}

func (d *Device) Cable() (*keyboard.Keyboard, int, error) {
	if d.Offline {
		return nil, -1, fmt.Errorf("preview mode")
	}
	found, err := d.Channels()
	if err != nil {
		return nil, -1, err
	}
	count := 0
	for _, c := range found {
		if c.Link == keyboard.LinkCable {
			count++
		}
	}
	if count != 1 {
		return nil, -1, fmt.Errorf("connect exactly one GMMK 3 PRO HE 75 via USB")
	}
	return d.openCable((*keyboard.Keyboard).ActiveProfile)
}

// CapsCable checks the selected command channel directly. Open still checks
// exclusive access, the exact path, USB identifiers, usage and report size.
func (d *Device) CapsCable() (*keyboard.Keyboard, int, error) {
	if d.Target == nil || !d.Target.PreloadCaps {
		return nil, -1, fmt.Errorf("select a supported USB keyboard")
	}
	return d.openCable((*keyboard.Keyboard).CapsProfile)
}

func (d *Device) openCable(profile func(*keyboard.Keyboard) (protocol.Profile, error)) (*keyboard.Keyboard, int, error) {
	kb, err := d.Open(keyboard.LinkCable)
	if err != nil {
		return nil, -1, err
	}
	kb.Trace = d.Activity.Trace("USB")
	p, err := profile(kb)
	if err != nil {
		kb.Close()
		return nil, -1, fmt.Errorf("check cable mode and close Glorious CORE: %w", err)
	}
	return kb, p.Profile, nil
}
func (d *Device) Profile() (int, error) {
	d.Mu.Lock()
	defer d.Mu.Unlock()
	kb, p, err := d.Cable()
	if kb != nil {
		kb.Close()
	}
	return p, err
}
