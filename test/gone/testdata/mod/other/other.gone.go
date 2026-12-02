//go:build gone

package other

import "ecs"

type Data struct {
	Value int `ecs:"dto"`
}

type Thing entity {
	Data *Data `ecs:"save"`
}

type ThingQuery query {
	Data *Data
}

type OtherWorld world {
	Thing
}

// Widget is a base entity for subclasses in other packages (D35).
type Pos struct {
	X int `ecs:"dto"`
}

type Label struct {
	Text string `ecs:"dto"`
}

type BigLabel struct {
	Label
	Size int `ecs:"dto"`
}

type Widget entity {
	Pos   *Pos   `ecs:"save"`
	Label *Label `ecs:"virtual, save"`
}

// Gadget is a local subclass, so Widget values carry a storage interface.
type Gadget entity {
	Widget
	Label *BigLabel
	Power *Data `ecs:"save"`
}

type WidgetWorld world {
	Widget
	Gadget
}
