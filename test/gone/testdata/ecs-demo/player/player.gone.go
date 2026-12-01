//go:build gone

package player

import "ecs"

type Stats struct {
	Name string `ecs:"a"`
	HP   int    `ecs:"a"`
}

type Position struct {
	X int `ecs:"a"`
	Y int `ecs:"a"`
}

type Player entity {
	Stats *Stats
	Pos   *Position
}

type PlayerQuery query {
	Stats *Stats
	Pos   *Position
}

type PlayerWorld world {
	Player
}
