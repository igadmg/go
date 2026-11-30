//go:build gone

package other

import "ecs"

type Data struct {
	Value int
}

type Thing entity {
	Data *Data
}

type ThingQuery query {
	Data *Data
}

type OtherWorld world {
	Thing
}

// Widget is a base entity for subclasses in other packages (D35).
type Pos struct {
	X int
}

type Label struct {
	Text string
}

type BigLabel struct {
	Label
	Size int
}

type Widget entity {
	Pos   *Pos
	Label *Label `ecs:"virtual"`
}

// Gadget is a local subclass, so Widget values carry a storage interface.
type Gadget entity {
	Widget
	Label *BigLabel
	Power *Data
}

type WidgetWorld world {
	Widget
	Gadget
}
