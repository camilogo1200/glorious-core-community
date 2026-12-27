package ui

import "gmmkctl/desktop/features/battery/domain"

type Controller struct{ history func() domain.Monitoring }

func New(s domain.Monitoring) *Controller                   { return NewBound(func() domain.Monitoring { return s }) }
func NewBound(current func() domain.Monitoring) *Controller { return &Controller{current} }

type Reading struct {
	At       int64
	Link     string
	Level    *int
	Lights   *int
	Raw      string
	Error    string
	Reliable bool
}
type Page struct {
	Readings []Reading
	More     bool
}

func (c *Controller) History(before int64) (Page, error) {
	page, err := c.history().Page(before)
	if err != nil {
		return Page{}, err
	}
	out := Page{Readings: make([]Reading, 0, len(page.Readings)), More: page.More}
	for _, s := range page.Readings {
		out.Readings = append(out.Readings, Reading{At: s.At, Link: s.Link, Level: s.Level, Lights: s.Lights, Raw: s.Raw, Error: s.Error, Reliable: s.Reliable()})
	}
	return out, nil
}

type Live struct {
	Options domain.Options
	Latest  []Reading
	Checked bool
	Alert   string
}

func (c *Controller) Current() (Live, error) {
	v, e := c.history().Current()
	r := Live{v.Options, []Reading{}, v.Checked, v.Alert}
	for _, s := range v.Latest {
		r.Latest = append(r.Latest, Reading{At: s.At, Link: s.Link, Level: s.Level, Lights: s.Lights, Raw: s.Raw, Error: s.Error, Reliable: s.Reliable()})
	}
	return r, e
}
func (c *Controller) Refresh() error                     { return c.history().Measure() }
func (c *Controller) Preferences(o domain.Options) error { return c.history().Configure(o) }
func (c *Controller) ClearHistory() error                { return c.history().Clear() }
