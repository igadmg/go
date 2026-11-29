//go:build gone

package main

import (
	"fmt"

	ecs "github.com/Mishka-Squat/goecs"
)

type Position component {
	X int
	Y int
}

type Velocity component {
	DX int
	DY int
}

type Mover entity {
	Name string
	Pos  *Position
	Vel  *Velocity
}

type MoverQuery query {
	Pos *Position
	Vel *Velocity
}

func main() {
	store := NewMoverStorage()

	for i := 1; i <= 3; i++ {
		e := store.Create()
		e.Name = fmt.Sprintf("mover-%d", i)
		e.Pos = &Position{X: i * 10}
		e.Vel = &Velocity{DX: i, DY: 2 * i}
	}

	for frame := 1; frame <= 3; frame++ {
		store.Each(func(e *Mover) {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		})

		fmt.Printf("frame %d: %d entities\n", frame, store.Len())
		store.Each(func(e *Mover) {
			fmt.Printf("  #%d %s pos=(%d,%d)\n", e.Id, e.Name, e.Pos.X, e.Pos.Y)
		})
	}
}
