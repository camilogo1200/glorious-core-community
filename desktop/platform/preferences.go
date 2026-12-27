package platform

import (
	"database/sql"
	"encoding/json"
	"errors"
)

func LoadPreference(db *sql.DB, name string, dst any) error {
	var value string
	err := db.QueryRow("SELECT value FROM preferences WHERE name=?", name).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(value), dst)
}
func SavePreference(db *sql.DB, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO preferences(name,value) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", name, string(raw))
	return err
}
