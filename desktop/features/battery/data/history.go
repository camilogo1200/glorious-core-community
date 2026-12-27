package data

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"gmmkctl/desktop/features/battery/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/keyboard"
	"io"
	"strconv"
	"time"
)

type Store struct{ DB *sql.DB }

var _ domain.Repository = Store{}
var _ domain.Source = Sensor{}

type sampleRecord struct {
	At         int64
	Link       string
	Level      sql.NullInt64
	Raw, Error string
}

func recordOf(s domain.Sample) sampleRecord {
	r := sampleRecord{At: s.At, Link: s.Link, Raw: s.Raw, Error: s.Error}
	if s.Level != nil {
		r.Level = sql.NullInt64{Int64: int64(*s.Level), Valid: true}
	}
	return r
}
func (r sampleRecord) sample() domain.Sample {
	s := domain.Sample{At: r.At, Link: r.Link, Raw: r.Raw, Error: r.Error}
	if r.Level.Valid {
		v := int(r.Level.Int64)
		s.Level = &v
	}
	return s
}

func (s Store) Record(sample domain.Sample) error {
	r := recordOf(sample)
	_, e := s.DB.Exec("INSERT OR IGNORE INTO battery(at,link,level,raw,error) VALUES(?,?,?,?,?)", r.At, r.Link, r.Level, r.Raw, r.Error)
	return e
}
func (s Store) History(before int64, limit int) ([]domain.Sample, error) {
	// Include all readings for each timestamp so the cursor never splits a pair.
	rows, e := s.DB.Query(`SELECT at,link,level,raw,error,(SELECT level FROM battery_lighting WHERE battery_lighting.at=battery.at) FROM battery WHERE at IN
 (SELECT DISTINCT at FROM battery WHERE (?=0 OR at<?) ORDER BY at DESC LIMIT ?) ORDER BY at DESC,link`, before, before, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Sample{}
	for rows.Next() {
		var r sampleRecord
		var lights *int
		if e = rows.Scan(&r.At, &r.Link, &r.Level, &r.Raw, &r.Error, &lights); e != nil {
			return nil, e
		}
		item := r.sample()
		item.Lights = lights
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s Store) Import(src io.Reader) error {
	reader := csv.NewReader(src)
	header, e := reader.Read()
	if e != nil || len(header) != 5 || header[0] != "time" || header[1] != "link" || header[2] != "level" || header[3] != "raw" || header[4] != "error" {
		return fmt.Errorf("unknown battery CSV")
	}
	for {
		row, e := reader.Read()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		at, e := time.Parse(time.RFC3339, row[0])
		if e != nil {
			return e
		}
		r := domain.Sample{At: at.UnixMilli(), Link: row[1], Raw: row[3], Error: row[4]}
		if row[2] != "" {
			v, e := strconv.Atoi(row[2])
			if e != nil || v < 0 || v > 100 {
				return fmt.Errorf("invalid battery percentage")
			}
			r.Level = &v
		}
		if e := s.Record(r); e != nil {
			return e
		}
	}
}

type Sensor struct {
	Bus *platform.Device
	// A fresh discovery scan already checked the radio link and read its
	// battery. Only a freshly scanned target may reuse that reading.
	FromScan bool
}

func (s Sensor) Read(t time.Time) []domain.Sample {
	s.Bus.Mu.Lock()
	defer s.Bus.Mu.Unlock()
	if s.Bus.Offline {
		return nil
	}
	var out []domain.Sample
	for _, link := range []keyboard.Link{keyboard.LinkCable, keyboard.LinkDongle} {
		if s.FromScan && link == keyboard.LinkDongle && s.Bus.Target != nil {
			if level := s.Bus.Target.Level; level != nil {
				out = append(out, domain.Sample{At: t.UnixMilli(), Link: string(link), Level: level})
			}
			continue
		}
		kb, e := s.Bus.Open(link)
		if e != nil {
			continue
		}
		r := domain.Sample{At: t.UnixMilli(), Link: string(link)}
		kb.Trace = s.Bus.Activity.Trace(string(link))
		if link == keyboard.LinkCable {
			b, err := kb.Battery()
			if err != nil {
				r.Error = err.Error()
			} else {
				r.Raw = fmt.Sprintf("% x", b.Raw)
			}
		} else {
			b, err := kb.DongleBattery()
			if err != nil {
				r.Error = err.Error()
			} else {
				r.Raw = fmt.Sprintf("% x", b.Raw)
				r.Level = &b.Level
			}
		}
		kb.Close()
		out = append(out, r)
	}
	return out
}
func (s Store) Options() (domain.Options, error) {
	opts := domain.Options{Keep: true, Low: true, Critical: true, Full: true}
	err := platform.LoadPreference(s.DB, "battery", &opts)
	return opts, err
}
func (s Store) SaveOptions(o domain.Options) error {
	return platform.SavePreference(s.DB, "battery", o)
}
func (s Store) Clear() error {
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM battery; DELETE FROM battery_lighting"); e != nil {
		return e
	}
	return tx.Commit()
}
func (s Store) RecordInterval(rows []domain.Sample, lights *int) error {
	if len(rows) == 0 {
		return nil
	}
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, v := range rows {
		r := recordOf(v)
		if _, e = tx.Exec("INSERT OR IGNORE INTO battery(at,link,level,raw,error) VALUES(?,?,?,?,?)", r.At, r.Link, r.Level, r.Raw, r.Error); e != nil {
			return e
		}
	}
	if lights != nil {
		if _, e = tx.Exec("INSERT OR IGNORE INTO battery_lighting(at,level) VALUES(?,?)", rows[0].At, *lights); e != nil {
			return e
		}
	}
	return tx.Commit()
}
