package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gmmkctl/keyboard"
)

var logHeader = []string{"time", "link", "level", "raw", "error"}

// cmdLog appends battery readings to a CSV file at a fixed interval. It sends
// read requests only, and opens the device for each reading so that other
// programs can use it in between.
func cmdLog(g *globals, args []string) error {
	fs := g.flagSet("log")
	every := fs.Duration("every", 5*time.Minute, "")
	total := fs.Duration("for", 0, "")
	out := fs.String("out", "", "")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *every < 30*time.Second {
		return errors.New("--every: want 30s or more")
	}
	if *total < 0 {
		return errors.New("--for: want a positive duration, or leave it out to run until stopped")
	}
	only, err := g.link()
	if err != nil {
		return err
	}
	path := *out
	if path == "" {
		if path, err = defaultLogPath(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	until := "until stopped (Ctrl+C)"
	var deadline time.Time
	if *total > 0 {
		deadline = time.Now().Add(*total)
		until = "until " + deadline.Format("15:04")
	}
	fmt.Printf("Logging the battery every %s to %s, %s.\n", *every, path, until)
	for {
		start := time.Now()
		rows := g.sample(start, only)
		if err := appendRows(path, rows); err != nil {
			return err
		}
		for _, r := range rows {
			fmt.Println(strings.Join(r, "  "))
		}
		next := start.Add(*every)
		if !deadline.IsZero() && next.After(deadline) {
			return nil
		}
		time.Sleep(time.Until(next))
	}
}

func defaultLogPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gmmkctl", "battery-log.csv"), nil
}

// sample takes one reading from every connected link (or only the given one)
// and returns one CSV row per link. Failures become rows too, so that gaps in
// the log explain themselves.
func (g *globals) sample(at time.Time, only keyboard.Link) [][]string {
	stamp := at.Format(time.RFC3339)
	found, err := keyboard.Find()
	if err != nil {
		return [][]string{logRow(stamp, string(only), "", nil, err)}
	}
	var rows [][]string
	seen := map[keyboard.Link]bool{}
	for _, c := range found {
		if (only != "" && c.Link != only) || seen[c.Link] {
			continue
		}
		seen[c.Link] = true
		rows = append(rows, g.sampleLink(stamp, c.Link))
	}
	if len(rows) == 0 {
		rows = append(rows, logRow(stamp, string(only), "", nil, keyboard.ErrNotFound))
	}
	return rows
}

func (g *globals) sampleLink(stamp string, link keyboard.Link) []string {
	kb, err := keyboard.Open(link)
	if err != nil {
		return logRow(stamp, string(link), "", nil, err)
	}
	defer kb.Close()
	kb.Trace = g.trace
	if link == keyboard.LinkDongle {
		b, err := kb.DongleBattery()
		level := ""
		if err == nil && b.Linked() && b.Level > 0 {
			level = strconv.Itoa(b.Level)
		}
		return logRow(stamp, string(link), level, b.Raw[:], err)
	}
	b, err := kb.Battery()
	if err != nil {
		return logRow(stamp, string(link), "", nil, err)
	}
	// The cable's battery reply is not decoded yet, so only its bytes are kept.
	return logRow(stamp, string(link), "", b.Raw[:], nil)
}

// logRow builds one CSV row. raw is left empty when nothing was read.
func logRow(stamp, link, level string, raw []byte, err error) []string {
	rawText, message := "", ""
	if strings.Trim(string(raw), "\x00") != "" {
		rawText = fmt.Sprintf("% x", raw)
	}
	if err != nil {
		message = err.Error()
	}
	return []string{stamp, link, level, rawText, message}
}

// appendRows adds rows to the file, writing the header first if it is new.
func appendRows(path string, rows [][]string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	if info.Size() == 0 {
		if err := w.Write(logHeader); err != nil {
			return err
		}
	}
	if err := w.WriteAll(rows); err != nil {
		return err
	}
	return f.Sync()
}
