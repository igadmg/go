# gogen-ecs differential

A small declaration set extracted from `mengine/pkg/gogen-test/game`:
`NationModelComponent` with `ecs:"a"`/`ecs:"a: NationId"` fields inside a
`NationEntity`. The `gogen` tree is plain Go for `gogen-ecs`; the `gone` tree
is the same declarations in `.gone`.

`gone/scripts/gogen-diff.sh` generates both and compares the accessor methods
on `NationEntity`. It uses `MENGINE` (default `../mengine`) to build `gogen`;
without it, the GONE output is checked against `expected.txt`, the gogen
baseline. The fixture is not part of `test.sh`: it needs the external mengine
module cache.
