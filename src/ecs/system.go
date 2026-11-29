package ecs

import "time"

type SystemI interface {
	IsDeferable

	Phase() int
	SetPhase(phase int)

	Update(dt time.Duration)
}

type OsSystemI interface {
	IsOsThread() bool
}

type System struct {
	phase int // what is phase?
}

func (s *System) Phase() int {
	return s.phase
}

func (s *System) SetPhase(phase int) {
	s.phase = phase
}
