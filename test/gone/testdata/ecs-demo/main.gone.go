//go:build gone

package main

import (
	"fmt"
	"slices"

	"ecs"

	"gone.test/ecsdemo/enemy"
	"gone.test/ecsdemo/player"
)

// The ecs:"a" fields give the entities accessors (D38): e.Value(),
// e.SetX(v), e.Enemy() and so on, instead of e.Name.Value, e.Pos.X.
type Name struct {
	Value string `ecs:"a, dto"`
}

type Position struct {
	X int `ecs:"a, dto"`
	Y int `ecs:"a, dto"`
}

type Velocity struct {
	DX int `ecs:"a, dto"`
	DY int `ecs:"a, dto"`
}

// Target is a component that stores a persistent reference to another entity.
type Target struct {
	Enemy enemy.EnemyRef `ecs:"a, dto"`
}

type Mover entity {
	Name   *Name     `ecs:"save"`
	Pos    *Position `ecs:"save"`
	Vel    *Velocity `ecs:"save"`
	Target *Target   `ecs:"save"`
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
		e.SetX(e.X() + e.DX())
		e.SetY(e.Y() + e.DY())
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
	world := NewMainWorld()

	var enemyRefs []enemy.EnemyRef
	for i := 1; i <= 2; i++ {
		e := world.Soldier.Make()
		e.SetHP(50 + i)
		e.SetX(i * 100)
		enemyRefs = append(enemyRefs, e.Ref())
	}

	var moverRefs []MoverRef
	for i := 1; i <= 3; i++ {
		e := world.Mover.Make()
		e.SetValue(fmt.Sprintf("mover-%d", i))
		e.SetX(i * 10)
		e.SetDX(i)
		e.SetDY(2 * i)
		e.SetEnemy(enemyRefs[(i-1)%len(enemyRefs)])
		moverRefs = append(moverRefs, e.Ref())
	}

	for i := 1; i <= 2; i++ {
		e := world.Player.Make()
		e.SetName(fmt.Sprintf("player-%d", i))
		e.SetHP(100 + i)
		e.SetX(i * 5)
	}

	for frame := 1; frame <= 3; frame++ {
		UpdateMovement(world)
		UpdatePlayers(world)
		UpdateEnemies(world)

		movers := slices.Collect(world.MoverQuery())
		players := slices.Collect(world.PlayerQuery())
		enemies := slices.Collect(world.EnemyQuery())

		fmt.Printf("frame %d: movers=%d players=%d enemies=%d\n",
			frame, len(movers), len(players), len(enemies))

		for _, row := range movers {
			if target, ok := row.Enemy(); ok {
				fmt.Printf("  mover  #%d %s pos=(%d,%d) target=#%d\n",
					row.Id.GetId(), row.Value(), row.X(), row.Y(), target.Id.GetId())
			} else {
				fmt.Printf("  mover  #%d %s pos=(%d,%d) target=stale\n",
					row.Id.GetId(), row.Value(), row.X(), row.Y())
			}
		}
		for _, row := range players {
			fmt.Printf("  player #%d %s hp=%d pos=(%d,%d)\n",
				row.Id.GetId(), row.Name(), row.HP(), row.X(), row.Y())
		}
		for _, row := range enemies {
			fmt.Printf("  enemy  #%d hp=%d pos=(%d,%d)\n",
				row.Id.GetId(), row.HP(), row.X(), row.Y())
		}

		if frame == 1 {
			// Lifecycle example: keep the old refs to show that generation
			// checks reject them after the slots are reused.
			staleMover := moverRefs[1]
			staleTarget := enemyRefs[1]

			moverRefs[1].Release()
			enemyRefs[1].Release()

			newEnemy := world.Soldier.Make()
			newEnemy.SetHP(60)
			newEnemy.SetX(300)
			newEnemyRef := newEnemy.Ref()

			newMover := world.Mover.Make()
			newMover.SetValue("mover-4")
			newMover.SetX(40)
			newMover.SetDX(4)
			newMover.SetDY(8)
			newMover.SetEnemy(newEnemyRef)

			_, moverOK := staleMover.Get()
			_, enemyOK := staleTarget.Get()
			fmt.Printf("lifecycle: freed mover-2/enemy-2; stale refs: mover=%t enemy=%t\n",
				!moverOK, !enemyOK)
			fmt.Printf("lifecycle: recreated mover-4 target=#%d\n", newEnemy.Id.GetId())
		}
	}
}
