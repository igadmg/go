# gogen-ecs differential

Accessor declarations extracted from gogen-test, the test packages of gogen:

- `game`: `NationModelComponent`/`NationEntity` with `ecs:"a"` and
  `ecs:"a: NationId"`;
- `np`: numeric/function fields (`SimpleComponent`, including unexported
  `callFn`) and a slice of refs (`RefComponent`);
- `ui/uix`: unexported fields `a`/`b`, with `ecs:"a: Bee"` naming the method;
- explicit query rows (`SimpleQuery`, `RefQuery`) to compare query accessors
  as well;
- an empty `TargetEntity` for the ref target.

The `gone` tree has the declarations in `.gone`. `gone/scripts/gogen-diff.sh`
builds it, takes the entity/query accessor methods of the generated code (the
standard ECS API is left out, `ecs.Seq` counts as gogen's `iter.Seq`) and
compares them with `expected.txt`, the recorded gogen-ecs output. It is part of
the `gogen-diff` job of `test.sh`, together with `full/check.sh`
([`full/README.md`](full/README.md)).

gogen itself is not run: the `main_gone` branch of mengine has no `cmd/gogen`.
The `gogen` tree is the input the baseline was recorded from, the same
declarations as plain Go. `bench-gogen` is the gogen side of
`gone/scripts/gogen-bench.sh`, which takes gogen from the `main` branch of
mengine and is run by hand.
