# gog component conformance

A GONE-adapted subset of `mengine/pkg/gogen-test/gfx`. It exercises the gog
features that bunnymark does not:

- gogen-gog's protocol: `NewX` = `Make`, `Construct()`, `Init(rs, params)`;
  construction and initialization are apart, so a live entity can be
  initialized again without allocating its owned entities again, and made
  dormant (`Store`) without being released (`TestConstructInitProtocol`);
- component `InitPersistent` generated from scalar `gog:"new"` fields
  (`DrawComponent.DrawCall`, `BoundComponent.Bound`);
- entity `InitPersistent` calling component `InitPersistent` with named
  parameters (`gog:"new: drawCall"`);
- inheritance (`DoubleDrawEntity`, `AnimatedSprite`) with component parameters;
- a user `Prepare` and `DeferPersistent` on `LayerComponent`; gog generates the
  `Defer` wrapper and the entity calls it;
- `prepare: { Layer: 'Named(LayerUI)' }` on an embedded base, rendered as
  `e.Layer.PrepareNamed(LayerUI)`;
- `gog:"new: '@.Render'"` on an embedded base: the value binds the base's
  `drawCall` parameter, so the base's `Draw` component calls the sprite's own
  `Render` (gogen-gog's `'@.Draw'` with the method renamed, since a GONE
  entity cannot have a `Draw` field and a `Draw` method);
- a nested component (`NestedComponent.Child`) with generated `InitPersistent`;
- an owned entity (`TrailComponent.Segment DrawEntityRef \`gog:"new"\``):
  `ConstructPersistent` allocates and constructs it in the owner's world
  (`GogAllocate`), `InitPersistent` calls `DrawEntity.Init(ecs.ReentrySet{},
  drawCall)`, `Defer` releases it; `ecs:"reference"` (`Peer`) is left alone;
- persistent/transient (`ViewComponent`): `ecs:"transient"` fields go to
  `InitTransient`/`ConstructTransient`/`DeferTransient`; `ecs.Ref.Store`
  releases the transient owned entity, `Restore` rebuilds it and the draw
  call; `Defer` is `DeferTransient` then `DeferPersistent`; one
  `ecs.ReentrySet` runs a component's pass once;
- a base component (`LabelComponent` embeds `PanelComponent` by value, with
  no tag): `LabelComponent.InitPersistent`/`InitTransient` expose the base's
  parameters and call the base's, and its construction, `Prepare` and
  `DeferTransient` chain to the base's, including the base's transient
  owned entity across `Store`/`Restore`;
- `NewFromPoolViewEntity` initializes a pooled entity again without
  constructing it (its owned entity stays), an empty pool makes a new one;
  `NewViewEntityBlock` allocates contiguous entities without initializing;
- an imported base (`derived.LabelSprite` embeds `gfx.DrawEntity`): the
  base's passes are in gfx's export data (gone generates gfx in an earlier
  round, also from a clean checkout), so the derived entity calls them
  (`e.DrawEntity.InitPersistent(rs, e.Render)`, `Prepare`, `Defer`) instead
  of handling the base's fields itself;
- `gog:"input"` doc tags: `CreateInputScheme`, `Select/Enable/Disable`,
  per-platform scheme types, aliases (`laptop: desktop`), `default` and an
  empty scheme (`empty: {}`) with no `Item` fields;
- `AnimatedSpriteStrange` adapted to pointer components;
- base `DrawEntity` gets `NewDrawEntity` even though its `_store` is the
  storage interface: the concrete `DrawEntityStorage` is looked up by name;
- `MarksComponent` owns a slice of entity refs: gog does not make them, but
  `Prepare` prepares each and `Defer` releases them all; `MarkEntity` writes
  its own `Prepare` and calls `GeneratedPrepare` from it (gfx uses its own
  generated code, which gone generates before `derived` reads gfx);
- abstract `ScreenEntity` (its `Model` is `ecs:"abstract"`) gets its passes
  and `Init` but no constructors; `PlainScreen` and `derived.Screen`
  override `Model`, and `derived.Screen` calls the imported base's passes;
- `gfx.TitleComponent` is held by no gfx entity, only by `derived.Titled`:
  gog generates its `InitPersistent` in gfx all the same; `Titled`'s
  `'#gfx.DefaultTitle'` makes derived's generated file import gfx, though
  no generated type names it;
- `derived.SubScreen` overrides `gfx.VirtualScreen`'s virtual `View` with
  `SubView` (embeds `gfx.VirtualView` and `OwnView`): the imported base's
  `Prepare`/`Defer` run the `VirtualView` part, `SubScreen` runs only
  `e.View.OwnView`'s, so each user pass runs once;
- `var _ interface{ GeneratedPrepare() } = MarkEntity{}` uses gog output
  before gog has written it: materialization still passes (clean checkout);
- no empty lifecycle methods.

Run:

```sh
cd test/gone/gogtest
GOROOT=/path/to/gone PATH=/path/to/gone/bin:$PATH gone test ./...
```

Not covered yet (adaptations from the original gfx):

- value component fields (`DrawCall DrawComponent`) are not supported by
  GONE entity fields; `AnimatedSpriteStrange` uses pointers instead;
- the input conformance uses the generic `gone.ext/gog/input` contract: it
  records item kind/props/callback and scheme selection, but does not create
  real engine key/mouse/gesture entities yet.
