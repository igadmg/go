# gog component conformance

A GONE-adapted subset of the `gfx` package of gogen-test. What it covers:

- the protocol: `NewX` = `Make`, `Construct()`, `Init(rs, params)`; construction
  and initialization are apart, so a live entity can be initialized again
  without allocating its owned entities again, and made dormant (`Store`)
  without being released (`TestConstructInitProtocol`);
- component `InitPersistent` generated from scalar `gog:"new"` fields
  (`DrawComponent.DrawCall`, `BoundComponent.Bound`);
- entity `InitPersistent` calling component `InitPersistent` with named
  parameters (`gog:"new: drawCall"`);
- inheritance (`DoubleDrawEntity`, `AnimatedSprite`) with component parameters;
- a user `Prepare` and `DisposePersistent` on `LayerComponent`; gog generates the
  `Dispose` wrapper and the entity calls it;
- `prepare: { Layer: 'Named(LayerUI)' }` on an embedded base, rendered as
  `e.Layer.PrepareNamed(LayerUI)`;
- `gog:"new: '@.Render'"` on an embedded base: the value binds the base's
  `drawCall` parameter, so the base's `Draw` component calls the sprite's own
  `Render` (an entity cannot have a `Draw` field and a `Draw` method);
- a nested component (`NestedComponent.Child`) with generated `InitPersistent`;
- an owned entity (`TrailComponent.Segment`, an `ecs.Ref[DrawEntity]` with
  `gog:"new: drawCall"`):
  `ConstructPersistent` allocates and constructs it in the owner's world
  (`GogAllocate`), `InitPersistent` calls `DrawEntity.Init(ecs.ReentrySet{},
  drawCall)`, `Dispose` releases it, `Store` and `Restore` of the owner put it to
  sleep and wake it; `ecs:"reference"` (`Peer`) is left alone;
- persistent/transient (`ViewComponent`): `ecs:"transient"` fields go to
  `InitTransient`/`ConstructTransient`/`DisposeTransient`; `ecs.Ref.Store`
  releases the transient owned entity, `Restore` rebuilds it and the draw
  call; `OnDispose` is `DisposeTransient` then `DisposePersistent`; one
  `ecs.ReentrySet` runs a component's pass once;
- a base component (`LabelComponent` embeds `PanelComponent` by value, with
  no tag): `LabelComponent.InitPersistent`/`InitTransient` expose the base's
  parameters and call the base's, and its construction, `Prepare` and
  `DisposeTransient` chain to the base's, including the base's transient
  owned entity across `Store`/`Restore`;
- `NewFromPoolViewEntity` initializes a pooled entity again without
  constructing it (its owned entity stays), an empty pool makes a new one;
  `NewViewEntityBlock` allocates contiguous entities without initializing;
- an imported base (`derived.LabelSprite` embeds `gfx.DrawEntity`): the
  base's passes are in gfx's export data (gone generates gfx in an earlier
  round, also from a clean checkout), so the derived entity calls them
  (`e.DrawEntity.InitPersistent(rs, e.Render)`, `Prepare`, `OnDispose`) instead
  of handling the base's fields itself;
- `AnimatedSpriteStrange` has a base and a component of its own that both take a
  draw call: the base's is bound to `Render`, its own stays a parameter;
- base `DrawEntity` gets `NewDrawEntity`: it has subclasses, but the concrete
  `DrawEntityStorage` exists and is looked up by name;
- `MarksComponent` owns a slice of entity refs: gog does not make them, but
  `Prepare` prepares each and `Dispose` releases them all; `MarkEntity` writes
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
  `Prepare`/`OnDispose` run the `VirtualView` part, `SubScreen` runs only
  `e.View.OwnView`'s, so each user pass runs once;
- `var _ interface{ GeneratedPrepare() } = MarkEntity{}` uses gog output
  before gog has written it: materialization still passes (clean checkout);
- `Dispose` through a handle of the base, a concrete or an abstract one, frees
  the derived entity (`TestDisposeThroughBase`);
- a component that owns `gfx.MarkEntity` refs (`derived.ShelfComponent`) runs the
  `Prepare` of the entity itself, here a `derived.DecoratedMark`, and skips refs
  of another type and freed ones (`TestPrepareThroughBaseRef`, D144);
- no empty passes are generated.

Run:

```sh
cd test/gone/gogtest
GOROOT=/path/to/gone PATH=/path/to/gone/bin:$PATH gone test ./...
```

Input codegen (`gog:"input"`) has a module of its own, `../goginput`. The rules
themselves are in
[`14.external-generators.md`](../../../gone/doc/14.external-generators.md) §6.
