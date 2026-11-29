//go:build gone

package demo

import (
	ecs "github.com/Mishka-Squat/goecs"
	lazy "github.com/hymkor/go-lazy"
)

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

// DemoLazy has annotation-driven lazy values.
type DemoLazy struct {
	Seed int
}

func (d *DemoLazy) lazy_Name() string { return "demo" }

// lazy:"set, ref"
func (d *DemoLazy) lazy_Count() int { return d.Seed }

func (d *DemoLazy) lazy_Items() []string { return []string{"a", "b"} }

// lazy:"set"
func (d *DemoLazy) lazy_Pair() (string, int) { return "pair", d.Seed }

func NewDemoLazy(seed int) *DemoLazy {
	d := &DemoLazy{Seed: seed}
	d.lazy_data_init()
	return d
}
