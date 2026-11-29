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
