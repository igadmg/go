package diff

import ecs "github.com/Mishka-Squat/goecs"

// NationModelComponent and NationEntity are the accessor subset copied from
// mengine/pkg/gogen-test/game.
type SaveTag struct {
	ecs.MetaTag `ecs:"component"`
}

type NationModelComponent struct {
	ecs.MetaTag `ecs:"component"`

	Id   int    `ecs:"a: NationId, dto"`
	Name string `ecs:"a, dto"`
}

type NationEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	SaveTag

	Model *NationModelComponent `ecs:"save, virtual"`
}

// Accessor patterns from gogen-test game/np/ui.
type SimpleComponent struct {
	ecs.MetaTag `ecs:"component"`

	Foo    int     `ecs:"a"`
	Bar    float32 `ecs:"a"`
	Baz    float32 `ecs:"a"`
	callFn func()  `ecs:"a"`
}

type SimpleEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype

	C *SimpleComponent
}

type UIComponent struct {
	ecs.MetaTag `ecs:"component"`

	a int `ecs:"a"`
	b int `ecs:"a: 'Bee'"`
}

type UIEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype

	C *UIComponent
}

type TargetEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
}

type RefComponent struct {
	ecs.MetaTag `ecs:"component"`

	Cols []ecs.Ref[TargetEntity] `ecs:"a"`
}

type RefEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype

	C *RefComponent
}

type SimpleQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query

	C *SimpleComponent
}

type RefQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query

	C *RefComponent
}
