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

// Target is a component that stores a persistent reference to another entity.
type Target struct {
	Enemy ecs.Ref[enemy.Enemy]
}

type Mover entity {
	Name   *Name
	Pos    *Position
	Vel    *Velocity
	Target *Target
}

type MoverQuery query {
	Name   *Name
	Pos    *Position
	Vel    *Velocity
	Target *Target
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

	var enemyRefs []ecs.Ref[enemy.Enemy]
	for i := 1; i <= 2; i++ {
		e := world.Soldier.Make()
		e.Health.HP = 50 + i
		e.Pos.X = i * 100
		enemyRefs = append(enemyRefs, world.Soldier.Ref(e))
	}

	for i := 1; i <= 3; i++ {
		e := world.Mover.Make()
		e.Name.Value = fmt.Sprintf("mover-%d", i)
		e.Pos.X = i * 10
		e.Vel.DX = i
		e.Vel.DY = 2 * i
		e.Target.Enemy = enemyRefs[(i-1)%len(enemyRefs)]
	}

	for i := 1; i <= 2; i++ {
		e := world.Player.Make()
		e.Stats.Name = fmt.Sprintf("player-%d", i)
		e.Stats.HP = 100 + i
		e.Pos.X = i * 5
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
			if target, ok := world.Soldier.Resolve(row.Target.Enemy); ok {
				fmt.Printf("  mover  #%d %s pos=(%d,%d) target=#%d\n",
					row.Id.GetId(), row.Name.Value, row.Pos.X, row.Pos.Y, target.Id.GetId())
			} else {
				fmt.Printf("  mover  #%d %s pos=(%d,%d) target=stale\n",
					row.Id.GetId(), row.Name.Value, row.Pos.X, row.Pos.Y)
			}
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
