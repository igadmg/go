# Full gogen-test GONE port (work in progress)

The `gone` tree is the `.gone` port of the ECS packages of
`mengine/pkg/gogen-test`: `gfx`, `ui`, `ui/uix`, `input`, `game`, `np` and
`dbg`, plus a minimal `raylib` stub. It builds with

    cd test/gone/gogen-diff/full/gone && go build ./...

The port deliberately differs where GONE requires it:

- entity components are pointers (`BoundComponent`, `DrawComponent`,
  `Component1_1_1`);
- the field `world` is `world_` (keyword in `.gone`), with `ecs:"a: World"`
  so the accessor keeps the gogen name;
- methods are removed: they collide with inherited field accessors and are
  not part of the generated API this tree compares;
- D39-incompatible save tags/DTOs and the embedded `SaveTag` component are
  adjusted so the generator accepts the tree.

## Differential

`check.sh` builds this tree, extracts entity/query accessors, DTO shapes and
the `XStorageI`/`XStorage` method inventory, and compares them with
`expected.txt`, the recorded gogen output for all packages (460 lines).

Recorded differences:

- `known-dto-diff.txt` — six DTO shapes (`ecs.Ref[T]` saved as `ecs.Id`, embedded DTOs, and
  the adjusted save tag on `TestEmptyModelEntity`);
- `known-storage-diff.txt` — 38 gogen `XStorageI` methods that GONE exposes
  under a different storage API (`XItem` vs `Get/As` etc.);
- `known-extra.txt` — 835 GONE-only lines, mostly the concrete `XStorage`
  surface and accessors inherited from embedded components.

The baseline was generated from `mengine/pkg/gogen-test` with the gogen
binary. The live gogen build is not wired yet: that external module needs
`gamemath v0.1.1`, which is absent from the read-only module cache. The
smaller live differential remains in [`../README.md`](../README.md).
