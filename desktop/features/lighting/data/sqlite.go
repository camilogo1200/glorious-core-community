package data

import (
	"database/sql"
	"encoding/json"
	"errors"
	"gmmkctl/desktop/features/lighting/domain"
	"time"
)

type Store struct{ DB *sql.DB }

// ConfirmedLighting returns a restore point for temporary USB diagnostics.
// A missing receipt must never cause a write of the app's default colours.
func (s Store) ConfirmedLighting(profile int) (domain.State, error) {
	var desired, sent []byte
	err := s.DB.QueryRow("SELECT desired, sent FROM lighting WHERE profile=?", profile).Scan(&desired, &sent)
	if err != nil {
		return domain.State{}, err
	}
	var current, last profileRecord
	if json.Unmarshal(desired, &current) != nil || json.Unmarshal(sent, &last) != nil {
		return domain.State{}, errors.New("missing or unreadable lighting snapshot")
	}
	st, prior := current.state(), last.state()
	if st.Validate(Codes()) != nil || prior.Validate(Codes()) != nil || domain.Between(st, prior).Any() {
		return domain.State{}, errors.New("invalid lighting or changes since last USB transfer")
	}
	return st, nil
}

func (s Store) Latest() int {
	var p int
	if s.DB.QueryRow("SELECT profile FROM lighting ORDER BY changed DESC LIMIT 1").Scan(&p) != nil {
		return 0
	}
	return p
}
func (s Store) Load(p int) (domain.State, error) {
	var raw string
	err := s.DB.QueryRow("SELECT desired FROM lighting WHERE profile=?", p).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Default(), nil
	}
	if err != nil {
		return domain.State{}, err
	}
	var stored profileRecord
	if err = json.Unmarshal([]byte(raw), &stored); err != nil {
		return domain.State{}, err
	}
	st := stored.state()
	return st, st.Validate(Codes())
}
func (s Store) Save(p int, st domain.State) error {
	raw, err := json.Marshal(recordOf(st))
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO lighting(profile,desired,changed) VALUES(?,?,?)
 ON CONFLICT(profile) DO UPDATE SET desired=excluded.desired,changed=excluded.changed`, p, string(raw), time.Now().UnixMilli())
	return err
}

// Older encoders represented an inactive key as an enabled black LED.
// Keep the encoding revision on the successful USB snapshot only. The
// desired state and the presets retained for the UI stay unchanged.
const overlayVersion = 1

type sentState struct {
	profileRecord
	OverlayVersion int `json:"overlayVersion"`
}

func (s Store) LegacyOverlay(p int) (domain.State, bool, error) {
	var raw sql.NullString
	err := s.DB.QueryRow("SELECT sent FROM lighting WHERE profile=?", p).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.State{}, false, nil
	}
	if err != nil {
		return domain.State{}, false, err
	}
	var last sentState
	// A missing or unreadable receipt cannot justify a startup write. Keep
	// the desired configuration usable even if its old receipt is damaged.
	if !raw.Valid || json.Unmarshal([]byte(raw.String), &last) != nil {
		return domain.State{}, false, nil
	}
	if last.OverlayVersion != 0 {
		return domain.State{}, false, nil
	}
	return last.state(), true, nil
}

func (s Store) MarkSent(p int, st domain.State) error {
	raw, err := json.Marshal(sentState{profileRecord: recordOf(st), OverlayVersion: overlayVersion})
	if err != nil {
		return err
	}
	_, err = s.DB.Exec("UPDATE lighting SET sent=?,sent_at=? WHERE profile=?", string(raw), time.Now().UnixMilli(), p)
	return err
}

// A factory reset affects every onboard profile. Keep the desired lighting,
// timestamps of edits, preferences and diagnostic history on this computer.
func (s Store) InvalidateReceipts() error {
	_, err := s.DB.Exec("UPDATE lighting SET sent=NULL, sent_at=NULL")
	return err
}
