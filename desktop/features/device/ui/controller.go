package ui

import "gmmkctl/desktop/features/device/domain"

type Controller struct{ service func() domain.Manager }

func New(s domain.Manager) *Controller                     { return NewBound(func() domain.Manager { return s }) }
func NewBound(current func() domain.Manager) *Controller   { return &Controller{current} }
func (c *Controller) Inspect() (domain.Snapshot, error)    { return c.service().Inspect() }
func (c *Controller) Settings() domain.Preferences         { return c.service().Settings() }
func (c *Controller) Configure(p domain.Preferences) error { return c.service().Configure(p) }
func (c *Controller) EditTimer(link int, deep bool, seconds uint16) (domain.Snapshot, error) {
	return c.service().EditTimer(link, deep, seconds)
}
func (c *Controller) SetWirelessIdle() (domain.Snapshot, error) {
	return c.service().SetWirelessIdle()
}
func (c *Controller) Restore() (domain.Snapshot, error) { return c.service().Restore() }
func (c *Controller) Frames() []domain.Frame            { return c.service().Frames() }
func (c *Controller) ClearFrames()                      { c.service().Clear() }
