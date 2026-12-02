//go:build gone

package player

import "ecs"

type Stats struct {
	Name string `ecs:"a, dto"`
	HP   int    `ecs:"a, dto"`
}

type Position struct {
	X int `ecs:"a, dto"`
	Y int `ecs:"a, dto"`
}

type Player entity {
	Stats *Stats    `ecs:"save"`
	Pos   *Position `ecs:"save"`
}

type PlayerQuery query {
	Stats *Stats
	Pos   *Position
}

type PlayerWorld world {
	Player
}
