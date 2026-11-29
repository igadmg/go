//go:build gone

package demo

import ecs "github.com/Mishka-Squat/goecs"

// DemoComponent is a GONE component declaration.
type DemoComponent component {
	Gold int
}

// DemoEntity is a GONE entity declaration.
type DemoEntity entity {
	Data *DemoComponent
}

// DemoQuery is a GONE query declaration.
type DemoQuery query {
	Data *DemoComponent
}
