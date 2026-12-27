package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"gmmkctl/protocol"
)

func bluePreset() protocol.Lighting {
	return protocol.Lighting{Effect: protocol.EffectStatic, Speed: 50, Brightness: 100, B: 255}
}

// Compare only outbound lighting. Never open a device, replay input, or print
// unrelated records. Expects a selection for one Apply and one keyboard.
func compareReports(r io.Reader, want [][]byte) error {
	scan := bufio.NewScanner(r)
	n := 0
	for line := 1; scan.Scan(); line++ {
		_, body, found := strings.Cut(scan.Text(), "SendReportToDevice ")
		if !found {
			continue
		}
		fields := strings.Fields(body)
		// CORE prints the numeric device ID before the report ID.
		if len(fields) < 3 || fields[1] != "00" {
			continue
		}
		switch strings.ToLower(fields[2]) {
		case "07", "08", "0c", "51":
		default:
			continue
		}
		if len(fields) != 1+protocol.ReportLen {
			return fmt.Errorf("line %d: expected %d lighting bytes", line, protocol.ReportLen)
		}
		if n == len(want) {
			return fmt.Errorf("extra lighting report at line %d", line)
		}
		for i, s := range fields[1:] {
			b, err := hex.DecodeString(s)
			if err != nil || len(b) != 1 {
				return fmt.Errorf("line %d: invalid byte at offset %d", line, i)
			}
			if b[0] != want[n][i] {
				return fmt.Errorf("line %d, report %d, byte offset %d: CORE %02X, expected %02X", line, n+1, i, b[0], want[n][i])
			}
		}
		n++
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if n != len(want) {
		return fmt.Errorf("found %d of %d lighting reports", n, len(want))
	}
	fmt.Printf("All %d outbound lighting reports match (%d bytes). No USB access.\n", n, n*protocol.ReportLen)
	return nil
}
