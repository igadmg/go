//go:build gone

package player

import "ecs"

type Stats struct {
	Name string
	HP   int
}

type Position struct {
	X int
	Y int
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
