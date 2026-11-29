//go:build gone

package main

import (
	"fmt"

	"ecs"
)

type Name struct {
	Value string
}

type Position struct {
	X int
	Y int
}

type Velocity struct {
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

type MainWorld world {
	Mover
}

// UpdateMovement is a plain Go system function over the world.
func UpdateMovement(w *MainWorld) {
	for e := range w.Mover.Enum() {
		e.Pos.X += e.Vel.DX
		e.Pos.Y += e.Vel.DY
	}
}

func main() {
	RegisterWorld()
	world := new(MainWorld)

	for i := 1; i <= 3; i++ {
		e := world.Mover.Make()
		e.Name.Value = fmt.Sprintf("mover-%d", i)
		e.Pos.X = i * 10
		e.Vel.DX = i
		e.Vel.DY = 2 * i
	}

	query := NewMoverQueryStorage()

	for frame := 1; frame <= 3; frame++ {
		UpdateMovement(world)

		query.CollectMover(world.Mover)
		fmt.Printf("frame %d: %d entities\n", frame, query.Len())
		query.Each(func(row MoverQuery) {
			fmt.Printf("  #%d %s pos=(%d,%d)\n", row.Id.GetId(), row.Name.Value, row.Pos.X, row.Pos.Y)
		})
	}
}
