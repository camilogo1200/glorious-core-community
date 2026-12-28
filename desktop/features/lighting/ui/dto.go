package ui

import "gmmkctl/desktop/features/lighting/domain"

type Edit struct {
	Action   domain.Action
	Zone     int
	Code     string
	Value    int
	Text     string
	Enabled  bool
	Continue bool
}
type Trial struct {
	Code, Colour string
	Level        int
}
type Status struct {
	Profile, Revision int
	Phase, Error      string
	CapsKey           bool
}
type Light struct {
	On     bool   `json:"on"`
	Colour string `json:"colour"`
	Level  int    `json:"level"`
	FX     string `json:"fx"`
	Cycle  bool   `json:"cycle"`
	Speed  int    `json:"speed"`
}
type Profile struct {
	Zones      []Light          `json:"zones"`
	Keys       map[string]Light `json:"keys"`
	Sides      map[string]Light `json:"sides"`
	Finish     int              `json:"finish"`
	LightTheme bool             `json:"light"`
}
type Snapshot struct {
	State       Profile
	ActiveKeys  map[string]Light
	ActiveSides map[string]Light
	DefaultKey  Light
	DefaultSide Light
	Status      Status
	CanUndo     bool
}

func project(s domain.Snapshot) Snapshot {
	st := s.State
	p := Profile{Zones: make([]Light, len(st.Zones)), Keys: make(map[string]Light, len(st.Keys)), Finish: st.Finish, LightTheme: st.LightTheme}
	for i, l := range st.Zones {
		p.Zones[i] = Light(l)
	}
	// The editor retains dormant presets. The renderer only receives the
	// overrides selected by the same domain predicate as the USB adapter.
	active := make(map[string]Light)
	for code, l := range st.Keys {
		p.Keys[code] = Light(l)
		if current, ok := st.KeyOverride(code); ok {
			active[code] = Light(current)
		}
	}
	p.Sides = make(map[string]Light, len(st.Sides))
	activeSides := make(map[string]Light)
	for code, l := range st.Sides {
		p.Sides[code] = Light(l)
		if current, ok := st.SideOverride(code); ok {
			activeSides[code] = Light(current)
		}
	}
	return Snapshot{
		State: p, ActiveKeys: active, DefaultKey: Light(st.DefaultIndividual(0)),
		ActiveSides: activeSides, DefaultSide: Light(st.DefaultIndividual(1)),
		Status: Status(s.Status), CanUndo: s.CanUndo,
	}
}
