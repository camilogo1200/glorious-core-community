// Package ui translates Wails requests and domain results at the edge of
// the lighting feature. Only explicit editor operations are bound.
package ui

import (
	"gmmkctl/desktop/features/lighting/domain"
	"slices"
)

type Controller struct {
	editor   func() domain.Editor
	codes    []string
	preview  bool
	capsLock func() bool
}

func New(editor domain.Editor, codes []string, preview bool) *Controller {
	return NewBound(func() domain.Editor { return editor }, codes, preview, func() bool { return false })
}
func NewBound(editor func() domain.Editor, codes []string, preview bool, capsLock func() bool) *Controller {
	return &Controller{editor: editor, codes: slices.Clone(codes), preview: preview, capsLock: capsLock}
}

func (c *Controller) CapsLock() bool { return c.capsLock() }
func (c *Controller) EnableCapsKey(enabled bool) (Status, error) {
	st, err := c.editor().EnableCapsKey(enabled)
	return Status(st), err
}

type Startup struct {
	Snapshot
	Codes       []string
	SideCodes   []string
	Palette     []string
	Levels      []int
	Preview     bool
	WavePeriods map[int]int
}

func (c *Controller) Startup() Startup {
	editor := c.editor()
	return Startup{
		Snapshot: project(editor.Snapshot()), Codes: slices.Clone(c.codes), SideCodes: slices.Clone(domain.SideCodes[:]),
		Palette: slices.Clone(domain.Palette), Levels: slices.Clone(domain.Levels), Preview: c.preview, WavePeriods: editor.WavePeriods(),
	}
}
func (c *Controller) Edit(edit Edit) (Snapshot, error) {
	result, err := c.editor().Edit(domain.Command(edit))
	if err != nil {
		return Snapshot{}, err
	}
	return project(result), nil
}
func (c *Controller) Status() Status { return Status(c.editor().Status()) }
func (c *Controller) Reconnect() (Status, error) {
	st, err := c.editor().Reconnect()
	return Status(st), err
}
func (c *Controller) Reapply() (Status, error) {
	st, err := c.editor().Reapply()
	return Status(st), err
}
func (c *Controller) Trial(t Trial) error { return c.editor().Trial(domain.Trial(t)) }
func (c *Controller) Observe(result, observed string) error {
	return c.editor().Observe(result, observed)
}
func (c *Controller) EndTrial() error                  { return c.editor().EndTrial() }
func (c *Controller) SetWavePeriod(step, ms int) error { return c.editor().SetWavePeriod(step, ms) }
func (c *Controller) DryRun(enabled bool) (Snapshot, error) {
	r, e := c.editor().DryRun(enabled)
	if e != nil {
		return Snapshot{}, e
	}
	return project(r), nil
}
