# gog component conformance

A GONE-adapted subset of `mengine/pkg/gogen-test/gfx`. It exercises the gog
features that bunnymark does not:

- component `Init` generated from scalar `gog:"new"` fields
  (`DrawComponent.DrawCall`, `BoundComponent.Bound`);
- entity constructors calling component `Init` with named parameters
  (`gog:"new: drawCall"`);
- inheritance (`DoubleDrawEntity`, `AnimatedSprite`) with component parameters;
- a user `Prepare` and `DeferPersistent` on `LayerComponent`; gog generates the
  `Defer` wrapper and the entity calls it;
- no empty lifecycle methods.

Run:

```sh
cd test/gone/gogtest
GOROOT=/path/to/gone PATH=/path/to/gone/bin:$PATH gone test ./...
```

Not covered yet (adaptations from the original gfx):

- `DrawEntity` is a base entity in GONE and therefore has no direct
  constructor; only its concrete subclasses are instantiated;
- `gog:"new: '@.Draw', prepare: { ... }"` on an embedded base is not
  interpreted; base fields are flattened instead;
- value component fields (`DrawCall DrawComponent`) are not supported by
  GONE entity fields;
- `AnimatedSpriteStrange` is omitted.
