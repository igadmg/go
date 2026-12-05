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
