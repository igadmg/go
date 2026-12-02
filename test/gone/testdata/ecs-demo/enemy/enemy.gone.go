//go:build gone

package enemy

import "ecs"

type Health struct {
	HP int `ecs:"a, dto"`
}

type Position struct {
	X int `ecs:"a, dto"`
	Y int `ecs:"a, dto"`
}

type Enemy entity {
	Health *Health   `ecs:"save"`
	Pos    *Position `ecs:"save"`
}

type EnemyQuery query {
	Health *Health
	Pos    *Position
}

type EnemyWorld world {
	Enemy
}
