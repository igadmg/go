# gogen-ecs differential

Accessor declarations extracted from `mengine/pkg/gogen-test`:

- `game`: `NationModelComponent`/`NationEntity` with `ecs:"a"` and
  `ecs:"a: NationId"`;
- `np`: numeric/function fields (`SimpleComponent`, including unexported
  `callFn`) and a slice of refs (`RefComponent`);
- `ui/uix`: unexported fields `a`/`b`, with `ecs:"a: Bee"` naming the method;
- explicit query rows (`SimpleQuery`, `RefQuery`) to compare query accessors
  as well;
- an empty `TargetEntity` for the ref target.

The `gogen` tree is plain Go for `gogen-ecs`; the `gone` tree is the same
declarations in `.gone`. `gone/scripts/gogen-diff.sh` generates both, filters
to entity/query accessor methods (the standard ECS API and gogen's implicit
`<Entity>Query` rows are excluded), normalizes `ecs.Seq`/`iter.Seq`, and
compares. It uses `MENGINE`
(default `../mengine`) to build `gogen`; without it, the GONE output is
checked against `expected.txt`, the gogen baseline. The fixture is not part of
`test.sh`: it needs the external mengine module cache.
