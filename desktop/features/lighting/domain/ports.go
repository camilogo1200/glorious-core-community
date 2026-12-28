package domain

// Outbound ports. No persistence format or USB handle crosses these boundaries.
type Repository interface {
	Load(profile int) (State, error)
	LegacyOverlay(profile int) (State, bool, error)
	Save(profile int, state State) error
	Indicator(profile int) (Indicator, error)
	SetIndicator(profile int, indicator Indicator) error
	RecordSent(profile int, state State, indicator Indicator) error
	WavePeriods(profile int) (map[int]int, error)
	SetWavePeriod(profile, step, ms int) error
}
type Output interface {
	Send(profile int, state State, changes Changes) error
}
type ProfileSource interface{ Profile() (int, error) }
type Log interface{ Observe(int, Observation) error }
type Ports struct {
	Store        Repository
	Device       Output
	Profiles     ProfileSource
	Observations Log
}

// Editor is the feature's inbound port. The UI can request changes, never
// replace an entire profile or bypass the diagnostic restoration guard.
type Editor interface {
	Snapshot() Snapshot
	Edit(Command) (Snapshot, error)
	DryRun(bool) (Snapshot, error)
	Status() Status
	EnableCapsKey(bool) (Status, error)
	Reconnect() (Status, error)
	Reapply() (Status, error)
	Trial(Trial) error
	Observe(result, observed string) error
	EndTrial() error
	WavePeriods() map[int]int
	SetWavePeriod(step, ms int) error
}
type Snapshot struct {
	State   State
	Status  Status
	CanUndo bool
}

var _ Editor = (*Service)(nil)
