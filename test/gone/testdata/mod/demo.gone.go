//go:build gone

package demo

import (
	"time"

	"ecs"
	"lazy"

	"gone.test/demo/other"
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
	To DemoEntityRef `ecs:"a"`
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

// Inheritance (D35): components embed components, entities embed one base
// entity, virtual fields may and abstract fields must be overridden.

type ScreenLayout struct {
	W int
}

type ScreenView struct {
	Title string
}

type SubScreenView struct {
	ScreenView
	Foreground int
}

type DeepView struct {
	SubScreenView
	Depth int
}

type ScreenModel struct {
	Value int
}

type SubScreenModel struct {
	ScreenModel
	Extra int
}

// Screen is abstract: Model has no storage in it, it cannot be created.
type Screen entity {
	Layout *ScreenLayout
	View   *ScreenView  `ecs:"virtual"`
	Model  *ScreenModel `ecs:"abstract"`
}

// PlainScreen provides the abstract Model with the same component.
type PlainScreen entity {
	Screen
	Model *ScreenModel
}

// SubScreen overrides both fields with subclasses of their components.
type SubScreen entity {
	Screen
	View  *SubScreenView `ecs:"virtual"`
	Model *SubScreenModel
}

// DeepScreen overrides View once more.
type DeepScreen entity {
	SubScreen
	View *DeepView
}

// ScreenQuery takes the base components; it finds every screen.
type ScreenQuery query {
	View  *ScreenView
	Model *ScreenModel
}

type ScreenWorld world {
	PlainScreen
	SubScreen
	DeepScreen
}

// Inheritance across packages (D35): the bases are in package other.

// FancyLabel embeds other.BigLabel, which embeds other.Label.
type FancyLabel struct {
	other.BigLabel
	Color int
}

type Clicks struct {
	N int
}

// Button extends other.Widget and overrides its virtual Label.
type Button entity {
	other.Widget
	Label  *FancyLabel
	Clicks *Clicks
}

// Knob extends the chain other.Gadget -> other.Widget.
type Knob entity {
	other.Gadget
	Label *FancyLabel
}

// LabelQuery takes a component of package other; it finds the overrides.
type LabelQuery query {
	Label *other.Label
}

type WidgetsWorld world {
	Button
	Knob
}
