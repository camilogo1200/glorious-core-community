package domain

import (
	"fmt"
	"slices"
)

type Action string

const (
	Power      Action = "power"
	ZonePower  Action = "zonePower"
	Enable     Action = "enable"
	Colour     Action = "colour"
	Brightness Action = "brightness"
	Speed      Action = "speed"
	Effect     Action = "effect"
	Cycle      Action = "cycle"
	Forget     Action = "forget"
	Theme      Action = "theme"
	Finish     Action = "finish"
	Undo       Action = "undo"
)

// A nonempty Code targets one key or side LED. Continue groups slider inputs into a
// single undo step, without postponing persistence or rendering.
type Command struct {
	Action   Action
	Zone     int
	Code     string
	Value    int
	Text     string
	Enabled  bool
	Continue bool
}

func (s State) individuals(zone int) map[string]Light {
	if zone == 1 {
		return s.Sides
	}
	return s.Keys
}

func (s State) DefaultIndividual(zone int) Light {
	l := s.Zones[zone]
	l.On, l.Cycle, l.FX = false, false, "Static"
	return l
}

// Changing a zone's effect clears only that zone's individual presets.
// Undo restores the complete previous snapshot.
func (s State) Apply(c Command, codes []string) (State, error) {
	validCode := c.Code == "" || c.Zone == 0 && slices.Contains(codes, c.Code) ||
		c.Zone == 1 && slices.Contains(SideCodes[:], c.Code)
	if c.Zone < 0 || c.Zone >= len(s.Zones) || !validCode {
		return State{}, fmt.Errorf("invalid lighting target")
	}
	n := s.Copy()
	switch c.Action {
	case Power:
		for i := range n.Zones {
			n.Zones[i].On = c.Enabled
		}
	case ZonePower:
		n.Zones[c.Zone].On = c.Enabled
	case Theme:
		n.LightTheme = !n.LightTheme
	case Finish:
		n.Finish = c.Value
	case Forget:
		if c.Code == "" {
			return State{}, fmt.Errorf("select a key or side LED to forget its colour")
		}
		delete(n.individuals(c.Zone), c.Code)
	default:
		l := s.Zones[c.Zone]
		if c.Code != "" {
			var ok bool
			if l, ok = s.individuals(c.Zone)[c.Code]; !ok {
				l = s.DefaultIndividual(c.Zone)
			}
		}
		l.On = true
		switch c.Action {
		case Enable:
			l.On = c.Enabled
		case Brightness:
			l.Level = c.Value
		case Speed:
			l.Speed = c.Value
		case Effect:
			l.FX = c.Text
			if l.FX == "Rainbow" || l.FX == "Glorious" {
				l.Cycle = true
			}
		case Colour, Cycle:
			if c.Action == Colour {
				l.Colour, l.Cycle = c.Text, false
			} else {
				l.Cycle = !l.Cycle
			}
			if l.FX == "Rainbow" || l.FX == "Glorious" {
				l.FX = "Static"
			}
		default:
			return State{}, fmt.Errorf("unknown lighting action %q", c.Action)
		}
		if c.Code != "" {
			n.individuals(c.Zone)[c.Code] = l
		} else {
			if c.Zone < 2 && l.FX != s.Zones[c.Zone].FX {
				clear(n.individuals(c.Zone))
			}
			n.Zones[c.Zone] = l
		}
	}
	if err := n.Validate(codes); err != nil {
		return State{}, err
	}
	return n, nil
}
