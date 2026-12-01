//go:build gone

package enemy

import "ecs"

type Health struct {
	HP int `ecs:"a"`
}

type Position struct {
	X int `ecs:"a"`
	Y int `ecs:"a"`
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
