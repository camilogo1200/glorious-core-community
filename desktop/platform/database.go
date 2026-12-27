package platform

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
)

func DatabasePath() (string, error) {
	root, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(root, "gmmkctl", "keyboard.sqlite"), nil
}
func Open(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return nil, e
		}
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=4000;
 PRAGMA journal_mode=WAL;
 CREATE TABLE IF NOT EXISTS lighting(
   profile INTEGER PRIMARY KEY, desired TEXT NOT NULL, sent TEXT,
   changed INTEGER NOT NULL, sent_at INTEGER);
 CREATE TABLE IF NOT EXISTS wave_timing(
   profile INTEGER NOT NULL, step INTEGER NOT NULL, period_ms INTEGER NOT NULL,
   PRIMARY KEY(profile,step));
 CREATE TABLE IF NOT EXISTS battery(
   at INTEGER NOT NULL, link TEXT NOT NULL, level INTEGER, raw TEXT NOT NULL, error TEXT NOT NULL,
   PRIMARY KEY(at,link));
 CREATE TABLE IF NOT EXISTS preferences(name TEXT PRIMARY KEY, value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS battery_lighting(at INTEGER PRIMARY KEY, level INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS observations(
   at INTEGER NOT NULL, profile INTEGER NOT NULL, code TEXT NOT NULL, colour TEXT NOT NULL, level INTEGER NOT NULL,
   result TEXT NOT NULL, observed TEXT NOT NULL);
 `)
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}
