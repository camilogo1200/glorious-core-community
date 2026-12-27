// Command lightinginfo inspects the wired GMMK 3 PRO HE 75 Wireless ANSI.
// It only requests the three version numbers read by CORE's HE handler.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"time"

	"gmmkctl/hid"
	"gmmkctl/keyboard"
	"gmmkctl/protocol"
)

func inspect() error {
	all, err := hid.Enumerate()
	if err != nil {
		return err
	}
	for _, col := range all {
		if col.VendorID == 0x3794 && col.ProductID == 0xb315 {
			fmt.Printf("3794:B315  bcdDevice=%04X  usage=%04X:%04X  in=%d  out=%d  feature=%d\n",
				col.Version, col.UsagePage, col.Usage, col.InputLen, col.OutputLen, col.FeatureLen)
		}
	}
	var cables []hid.Info
	for _, c := range keyboard.Candidates(all) {
		if c.Link == keyboard.LinkCable {
			cables = append(cables, c.Info)
		}
	}
	if len(cables) != 1 {
		return fmt.Errorf("expected one 3794:B315 cable command channel, found %d", len(cables))
	}
	// Use the same profile and LED queries as the earlier side-light sweep.
	// The board can repeat a preceding RF reply when LED is queried last.
	kb, err := keyboard.OpenPath(keyboard.LinkCable, cables[0].Path)
	if err != nil {
		return err
	}
	_, err = kb.ActiveProfile()
	if err != nil {
		kb.Close()
		return err
	}
	led, err := kb.LEDVersion()
	kb.Close()
	if err != nil {
		fmt.Println("LED version unavailable:", err)
	} else {
		fmt.Println(led)
	}
	if err := keyboard.CheckAccess(); err != nil {
		return err
	}
	dev, err := hid.Open(cables[0])
	if err != nil {
		return err
	}
	defer dev.Close()
	// Fixed queries from CORE 2.1.24 PrepareGetFWVersion. No user-supplied
	// opcode or data. RF version is absent from the main application's API.
	for _, query := range []struct {
		name string
		op   byte
	}{{"KB", 0xf0}, {"RF", 0x80}} {
		request := [protocol.ReportLen]byte{1: query.op, 8: 255 - query.op}
		var payload []byte
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				fmt.Printf("Retry %s version after %v\n", query.name, err)
				time.Sleep(700 * time.Millisecond)
			}
			if err := dev.SetFeature(request[:]); err != nil {
				return fmt.Errorf("request %s version: %w", query.name, err)
			}
			time.Sleep(550 * time.Millisecond)
			var reply [protocol.ReportLen]byte
			if err := dev.GetFeature(reply[:]); err != nil {
				return err
			}
			payload, err = protocol.Payload(protocol.Opcode(query.op), reply[:])
			if err == nil {
				break
			}
		}
		if err != nil {
			return err
		}
		if len(payload) < 2 {
			return fmt.Errorf("short %s response", query.name)
		}
		fmt.Printf("%sv%x\n", query.name, binary.LittleEndian.Uint16(payload))
	}
	return nil
}

func main() {
	if err := inspect(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
