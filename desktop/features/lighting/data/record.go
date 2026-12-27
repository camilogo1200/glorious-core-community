package data

import "gmmkctl/desktop/features/lighting/domain"

// The on-disk schema predates the feature split. Keep it independent of
// the UI projection and the domain's field names.
type lightRecord struct {
	On     bool   `json:"on"`
	Colour string `json:"colour"`
	Level  int    `json:"level"`
	FX     string `json:"fx"`
	Cycle  bool   `json:"cycle"`
	Speed  int    `json:"speed"`
}
type profileRecord struct {
	Zones      []lightRecord          `json:"zones"`
	Keys       map[string]lightRecord `json:"keys"`
	Sides      map[string]lightRecord `json:"sides,omitempty"`
	Finish     int                    `json:"finish"`
	LightTheme bool                   `json:"light"`
}

func recordOf(st domain.State) profileRecord {
	r := profileRecord{Zones: make([]lightRecord, len(st.Zones)), Keys: make(map[string]lightRecord, len(st.Keys)), Finish: st.Finish, LightTheme: st.LightTheme}
	for i, l := range st.Zones {
		r.Zones[i] = lightRecord(l)
	}
	for code, l := range st.Keys {
		r.Keys[code] = lightRecord(l)
	}
	r.Sides = make(map[string]lightRecord, len(st.Sides))
	for code, l := range st.Sides {
		r.Sides[code] = lightRecord(l)
	}
	return r
}
func (r profileRecord) state() domain.State {
	st := domain.State{Zones: make([]domain.Light, len(r.Zones)), Finish: r.Finish, LightTheme: r.LightTheme}
	for i, l := range r.Zones {
		st.Zones[i] = domain.Light(l)
	}
	if r.Keys != nil {
		st.Keys = make(map[string]domain.Light, len(r.Keys))
		for code, l := range r.Keys {
			st.Keys[code] = domain.Light(l)
		}
	}
	// Profiles from 0.1.5 and earlier have no individual side colours.
	st.Sides = make(map[string]domain.Light, len(r.Sides))
	for code, l := range r.Sides {
		st.Sides[code] = domain.Light(l)
	}
	return st
}

var _ domain.Repository = Store{}
var _ domain.Log = Store{}
var _ domain.Output = USB{}
