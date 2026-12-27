package domain

import (
	"testing"
	"time"
)

type sampleStore struct{ rows []Sample }

func TestCachedBattery(t *testing.T) {
	level := 94
	for raw, want := range map[string]bool{
		"00 5e 64 00 01 01 01": false,
		"01 5e 64 00 01 01 01": true,
		"00 5e":                false, "01 5e": true, "": true, "bad": false,
	} {
		s := Sample{Link: "dongle", Level: &level, Raw: raw}
		if s.Reliable() != want {
			t.Errorf("wrong link decision for %q", raw)
		}
	}
}

func (s *sampleStore) Record(r Sample) error { s.rows = append(s.rows, r); return nil }
func (s *sampleStore) History(before int64, limit int) ([]Sample, error) {
	var rows []Sample
	for _, r := range s.rows {
		if before == 0 || r.At < before {
			rows = append(rows, r)
		}
	}
	return rows, nil
}

type source struct{ readings []Sample }

func (s source) Read(time.Time) []Sample { return s.readings }

func TestBatteryIntervals(t *testing.T) {
	var sensor source
	for i := int64(241); i > 0; i-- {
		level := int(i % 101)
		sensor.readings = append(sensor.readings, Sample{At: i, Link: "cable"}, Sample{At: i, Link: "dongle", Level: &level})
	}
	s := Service{Store: &sampleStore{}, Sensor: sensor}
	if err := s.Sample(); err != nil {
		t.Fatal(err)
	}
	first, err := s.Page(0)
	if err != nil || len(first.Readings) != 480 || !first.More {
		t.Fatal(err, len(first.Readings), first.More)
	}
	next, err := s.Page(first.Readings[479].At)
	if err != nil || len(next.Readings) != 2 || next.More || next.Readings[0].At != 1 || next.Readings[1].At != 1 {
		t.Fatal(err, next)
	}
	if next.Readings[0].Reliable() || !next.Readings[1].Reliable() {
		t.Fatal(next)
	}
	zero := 0
	if (Sample{Level: &zero}).Reliable() {
		t.Fatal("uncertain zero treated as measured")
	}
	if (Sample{Level: next.Readings[1].Level, Error: "offline"}).Reliable() {
		t.Fatal("failed measurement shown as valid")
	}
}
