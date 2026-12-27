package main

import (
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/features/lighting/ui"
	"gmmkctl/desktop/platform"
	"testing"
)

func TestWavePeriodIsLocalAndScoped(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	out := &fake{}
	start := func(p int) *domain.Service {
		s, err := domain.New(testPorts(data.Store{DB: db}, out), data.Codes(), p, true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := start(0)
	ctrl := ui.New(s, data.Codes(), false)
	if err := ctrl.SetWavePeriod(0, 4600); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.SetWavePeriod(10, 2100); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]int{{-1, 500}, {21, 500}, {0, 100}, {0, 60001}} {
		if err := ctrl.SetWavePeriod(bad[0], bad[1]); err == nil {
			t.Fatal(bad)
		}
	}
	s.Close()
	s = start(1)
	if len(s.WavePeriods()) != 0 {
		t.Fatal("profile leaked")
	}
	s.Close()
	s = start(0)
	ctrl = ui.New(s, data.Codes(), false)
	if ctrl.Startup().WavePeriods[0] != 4600 || ctrl.Startup().WavePeriods[10] != 2100 {
		t.Fatal(ctrl.Startup().WavePeriods)
	}
	if err := ctrl.SetWavePeriod(10, 0); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = start(0)
	if len(s.WavePeriods()) != 1 || s.WavePeriods()[0] != 4600 {
		t.Fatal(s.WavePeriods())
	}
	s.Close()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM lighting").Scan(&count); err != nil || count != 0 || out.calls != 0 {
		t.Fatal(count, out.calls, err)
	}
}
