//go:build gone

package enemy

import "ecs"

type Health struct {
	HP int
}

type Position struct {
	X int
	Y int
}

type Enemy entity {
	Health *Health
	Pos    *Position
}

type EnemyQuery query {
	Health *Health
	Pos    *Position
}

type EnemyWorld world {
	Enemy
}
