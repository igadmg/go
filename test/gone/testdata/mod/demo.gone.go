//go:build gone

package demo

import (
	"time"

	"ecs"
	"lazy"
)

// DemoComponent is an ordinary Go struct used as a component.
type DemoComponent struct {
	Gold int `ecs:"a, dto"`
}

// DemoEntity is a GONE entity declaration.
type DemoEntity entity {
	Data *DemoComponent `ecs:"ref"`
	When *time.Time     `ecs:"optional"`
}

// DemoQuery is a GONE query declaration.
type DemoQuery query {
	Data *DemoComponent `ecs:"ref"`
	When *time.Time     `ecs:"optional"`
}

// DemoWorld lists the entities that belong to it.
type DemoWorld world {
	DemoEntity
}

// DemoLevel is a named field type of DemoFlags.
type DemoLevel uint8

// DemoFlags packs C-like bit fields into one uint64, first field in the most
// significant bits. It lowers to struct{ Value uint64 } plus generated
// DemoFlagsXBits/Shift/Mask constants and GetX/SetX accessors.
type DemoFlags bits {
	Visible bool      : 1
	_       uint8     : 3
	Level   DemoLevel : 4
	Count   uint64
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

type SharedPos struct {
	X int
}

type Alpha entity {
	Pos *SharedPos
}

type Beta entity {
	Pos *SharedPos
}

type SharedQuery query {
	Pos *SharedPos
}

type MultiWorld world {
	Alpha
	Beta
}

// DemoLink is a component with a reference into DemoWorld.
type DemoLink struct {
	To DemoEntityRef
}

// Linker lives in LinkWorld and points at DemoEntity values of DemoWorld.
type Linker entity {
	Link *DemoLink
}

// LinkWorld references DemoWorld; whether those references survive a save
// depends on whether DemoWorld is saved together with it.
type LinkWorld world {
	Linker
}
