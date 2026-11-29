//go:build gone

package main

import (
	"fmt"
	"time"

	ecs "github.com/Mishka-Squat/goecs"
)

type Name component {
	Value string
}

type Position component {
	X int
	Y int
}

type Velocity component {
	DX int
	DY int
}

type Mover entity {
	Name *Name
	Pos  *Position
	Vel  *Velocity
}

type MoverQuery query {
	Name *Name
	Pos  *Position
	Vel  *Velocity
}

type MovementSystem system {
	Store *MoverStorage
}

func (s *MovementSystem) Update(dt time.Duration) {
	s.Store.Each(func(e *Mover) {
		e.Pos.X += e.Vel.DX
		e.Pos.Y += e.Vel.DY
	})
}

func (s *MovementSystem) Defer() {}

func main() {
	store := NewMoverStorage()

	for i := 1; i <= 3; i++ {
		e := store.Create()
		e.Name = &Name{Value: fmt.Sprintf("mover-%d", i)}
		e.Pos = &Position{X: i * 10}
		e.Vel = &Velocity{DX: i, DY: 2 * i}
	}

	movement := &MovementSystem{Store: store}
	query := NewMoverQueryStorage()

	for frame := 1; frame <= 3; frame++ {
		movement.Update(time.Second)

		query.CollectMover(store)
		fmt.Printf("frame %d: %d entities\n", frame, query.Len())
		query.Each(func(row MoverQuery) {
			fmt.Printf("  #%d %s pos=(%d,%d)\n", row.Id, row.Name.Value, row.Pos.X, row.Pos.Y)
		})
	}
}
