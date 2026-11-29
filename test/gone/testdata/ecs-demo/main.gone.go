//go:build gone

package main

import (
	"fmt"

	"ecs"

	"gone.test/ecsdemo/enemy"
	"gone.test/ecsdemo/player"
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
	player.Player
	Soldier enemy.Enemy
}

func UpdateMovement(w *MainWorld) {
	for e := range w.Mover.Enum() {
		e.Pos.X += e.Vel.DX
		e.Pos.Y += e.Vel.DY
	}
}

func UpdatePlayers(w *MainWorld) {
	for e := range w.Player.Enum() {
		e.Stats.HP++
	}
}

func UpdateEnemies(w *MainWorld) {
	for e := range w.Soldier.Enum() {
		e.Health.HP++
	}
}

func main() {
	world := new(MainWorld)

	for i := 1; i <= 3; i++ {
		e := world.Mover.Make()
		e.Name.Value = fmt.Sprintf("mover-%d", i)
		e.Pos.X = i * 10
		e.Vel.DX = i
		e.Vel.DY = 2 * i
	}

	for i := 1; i <= 2; i++ {
		e := world.Player.Make()
		e.Stats.Name = fmt.Sprintf("player-%d", i)
		e.Stats.HP = 100 + i
		e.Pos.X = i * 5
	}

	for i := 1; i <= 2; i++ {
		e := world.Soldier.Make()
		e.Health.HP = 50 + i
		e.Pos.X = i * 100
	}

	movers := NewMoverQueryStorage()
	players := player.NewPlayerQueryStorage()
	enemies := enemy.NewEnemyQueryStorage()

	for frame := 1; frame <= 3; frame++ {
		UpdateMovement(world)
		UpdatePlayers(world)
		UpdateEnemies(world)

		movers.CollectMover(world.Mover)
		players.CollectPlayer(world.Player)
		enemies.CollectEnemy(world.Soldier)

		fmt.Printf("frame %d: movers=%d players=%d enemies=%d\n",
			frame, movers.Len(), players.Len(), enemies.Len())

		movers.Each(func(row MoverQuery) {
			fmt.Printf("  mover  #%d %s pos=(%d,%d)\n", row.Id.GetId(), row.Name.Value, row.Pos.X, row.Pos.Y)
		})
		players.Each(func(row player.PlayerQuery) {
			fmt.Printf("  player #%d %s hp=%d pos=(%d,%d)\n",
				row.Id.GetId(), row.Stats.Name, row.Stats.HP, row.Pos.X, row.Pos.Y)
		})
		enemies.Each(func(row enemy.EnemyQuery) {
			fmt.Printf("  enemy  #%d hp=%d pos=(%d,%d)\n",
				row.Id.GetId(), row.Health.HP, row.Pos.X, row.Pos.Y)
		})
	}
}
