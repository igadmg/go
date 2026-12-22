// Package byhand has a component with a DTO written by hand, in
// a .go file, for the entities of another package (D108).
package byhand

// Angle is saved in degrees.
type Angle struct{ tenths int }

type AngleDto struct{ Degrees float64 }

func (a *Angle) Dto() AngleDto      { return AngleDto{float64(a.tenths) / 10} }
func (a *Angle) FromDto(d AngleDto) { a.tenths = int(d.Degrees * 10) }

func (a *Angle) Set(tenths int) { a.tenths = tenths }
func (a *Angle) Tenths() int    { return a.tenths }
