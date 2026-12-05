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

This is the GONE side of the full differential. The live gogen side and the
comparison script are not wired yet: the external `pkg/gogen-test` needs
`gamemath v0.1.1`, which is not in the read-only module cache, and the
entity/query accessor sets still have known embedded-component differences.
The current committed differential remains
[`../README.md`](../README.md).
