package comp

import (
	"ecs"
)

// RegisterQueries registers every query source of this package. The global
// query phase runs it once, after the main world is installed.
func RegisterQueries() bool {
	registered := false
	ecs.RegisterQueryEntity(Holder_Type.Id)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
