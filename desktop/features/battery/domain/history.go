package domain

import (
	"strings"
	"time"
)

type Sample struct {
	At     int64
	Link   string
	Level  *int
	Lights *int
	Raw    string
	Error  string
}
type Repository interface {
	Record(Sample) error
	History(before int64, limit int) ([]Sample, error)
}
type Source interface{ Read(time.Time) []Sample }
type Service struct {
	Store  Repository
	Sensor Source
}

func (s Service) Sample() error {
	for _, r := range s.Sensor.Read(time.Now()) {
		if err := s.Store.Record(r); err != nil {
			return err
		}
	}
	return nil
}

// A V106 receiver can keep its last charge byte after losing the radio
// link. Check stored and imported readings too, without rewriting history.
// Discovery supplies only a level after independently verifying the link.
func (s Sample) Reliable() bool {
	if s.Link != "dongle" || s.Level == nil || *s.Level <= 0 || *s.Level > 100 || s.Error != "" {
		return false
	}
	if s.Raw == "" {
		return true
	}
	fields := strings.Fields(s.Raw)
	return len(fields) >= 2 && fields[0] == "01"
}

type Page struct {
	Readings []Sample
	More     bool
}
type History interface {
	Page(before int64) (Page, error)
}

const pageSize = 240

func (s Service) Page(before int64) (Page, error) {
	rows, err := s.Store.History(before, pageSize+1)
	if err != nil {
		return Page{}, err
	}
	// Rows sharing a timestamp form a single sampling interval. Return
	// both links together and keep the next interval for the next page.
	count := 0
	for i, row := range rows {
		if i == 0 || rows[i-1].At != row.At {
			count++
		}
		if count > pageSize {
			return Page{Readings: rows[:i], More: true}, nil
		}
	}
	return Page{Readings: rows}, nil
}
