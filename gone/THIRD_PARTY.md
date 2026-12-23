# Third-party code in the GONE tree

GONE is a fork of the Go toolchain. Everything under `src/` is covered by
the repository `LICENSE` (BSD-style, The Go Authors) unless a package says
otherwise. This file lists the libraries that were imported into `GOROOT/src`
as standard packages and where they came from.

When you change one of these packages, keep its copyright header and its
`LICENSE` file. New files written for GONE may use the GONE header, but they
must not point at an MIT `LICENSE` file in the same directory as if it were
the BSD license.

| Path in tree | Origin | License | Copyright holder | Version / notes |
|---|---|---|---|---|
| `src/ecs/**` | github.com/Mishka-Squat/goecs, written by the GONE author | BSD (repository `LICENSE`) | The GONE Authors / Igor Karatayev | Moved into GOROOT in commit 40e3be3c97; every file carries the GONE header. |
| `src/lazy/of.go`, `src/lazy/of2.go` | github.com/hymkor/go-lazy | MIT (`src/lazy/LICENSE`) | (c) 2020 zetamatta (hymkor) | Heavily modified. Upstream only has `Of`/`New`/`Pair`. `OfFn`, `OfFnCached`, `Of2Fn` and the `ref ...any` API were added later; the in-tree history does not say who wrote them (imported in commit a86fb145af). Upstream commit unknown. |
| `src/lazy/doc.go`, `src/lazy/*_test.go` | written for GONE | BSD (repository `LICENSE`) | The GONE Authors | |
| `src/xiter/**` | deedles.dev/xiter (github.com/DeedleFake/xiter) | MIT (`src/xiter/LICENSE`) | (c) 2023 DeedleFake | Taken from an older upstream version, commit unknown. Tests were ported from `mengine/pkg/xiter`. Local additions include `Glue`, `LeftJoin`, `Link`, `Cast*`, `Step`, `Even`, `Odd`, `Seq2A/B` and `Comparable`. `LICENSE` is the standard MIT text with the upstream copyright line; it is not a byte-for-byte copy of the upstream file. |
| `src/xiter/internal/xheap` | container/heap, through deedles.dev/xiter | BSD (Go Authors) + MIT (DeedleFake) | The Go Authors; DeedleFake | Generic copy of container/heap. |
| `src/gamemath/vector2/**` | github.com/EliCDavis/vector (`vector2` package), through the GONE author's gamemath library | MIT (`src/gamemath/vector2/LICENSE`) | (c) 2023 Eli Davis | Much of the method set and doc comments match upstream (`FromArray`, `Perpendicular`, `Round`, `CeilToInt`, `Midpoint`, `Fill`, …). Upstream uses `Vector[T]` with unexported fields; here it is `Of[T]` with exported `X`/`Y`. The rotation helpers (`RotateVector`, `MulRot`, `InvMulRot`) mirror Box2D's `b2Rot` functions (MIT, Erin Catto); this is not verified. `LICENSE` is the standard MIT text with the upstream copyright line. Upstream commit unknown. |
| `src/gamemath/**` (except `vector2/**`) | GONE author's gamemath library (`github.com/Mishka-Squat/gamemath` in mengine) | MIT (`src/gamemath/LICENSE`) | (c) 2025 Igor Karatayev | Ported from `mengine/pkg/gamemath`: `doc.go`, `mathex.go`, `aabb2`, `bvh2`, `circle2`, `contains2`, `line2`, `projection2`, `rect2`, `test`, `transform2`, `vector3`, `vector4`, `experiments`. Tests were adapted to the small `internal/testassert` shim and to the fork's float64 `goex/mathex` (the mengine version rounds through float32). |
| `src/goex/**` (except `gobex`) | written by the GONE author, the goex library (`github.com/Mishka-Squat/goex` in mengine) | BSD (repository `LICENSE`) | The GONE Authors / Igor Karatayev | Imported in commit 848b9ba8d0; the rest was ported from `mengine/pkg/goex`: `anyslice`, `astex`, `async`, `binaryex`, `bufioex`, `cpp`, `errorsex`, `fsex`, `image/colorex`, `maptree`, `mapvector`, `netex`, `osex`, `pprofex`, `randex`, `reflectex`, `runtimeex`, `sortex`, `strconvex`, `stringsex`, `timeex`. `stringsex.Title` uses a local Unicode implementation instead of `golang.org/x/text`, and the tests use `internal/testassert`. Not ported: `csvex` (mengine `log`, `orderedmap`, `strcase`) and `yamlex` (`go.yaml.in/yaml/v4`) — GOROOT cannot depend on those modules. `gobex` keeps the fork's implementation and tests. `goex/syncex/map.go` doc comments are copied from `sync.Map` (Go Authors, BSD). |
| `src/goex/gobex/**` | fork of encoding/gob | BSD (repository `LICENSE`) | The Go Authors | Go Authors headers are kept. `decode_any.go` and the `*Ex` encoder/decoder extensions are GONE additions. `saferio.go` is a copy of `internal/saferio` (Copyright 2022 The Go Authors), now attributed in its header. |
| `src/constraints` | golang.org/x/exp/constraints | BSD (repository `LICENSE`; same Go Authors BSD text as x/exp) | (c) 2021 The Go Authors | Same declarations as current x/exp (`Ordered = cmp.Ordered`, `//go:fix inline`). |
