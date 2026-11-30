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
| `src/xiter/**` | deedles.dev/xiter (github.com/DeedleFake/xiter) | MIT (`src/xiter/LICENSE`) | (c) 2023 DeedleFake | Taken from an older upstream version: the package doc still says "compatible with, but not requiring, Go 1.23", and current upstream has dropped that line. Upstream commit unknown. Local additions include `Glue`, `LeftJoin`, `Link`, `Cast*`, `Step`, `Even`, `Odd`, `Seq2A/B` and `Comparable`. `LICENSE` is the standard MIT text with the upstream copyright line; it is not a byte-for-byte copy of the upstream file. |
| `src/xiter/internal/xheap` | container/heap, through deedles.dev/xiter | BSD (Go Authors) + MIT (DeedleFake) | The Go Authors; DeedleFake | Generic copy of container/heap. |
| `src/gamemath/vector2/**` | github.com/EliCDavis/vector (`vector2` package), through the GONE author's gamemath library | MIT (`src/gamemath/vector2/LICENSE`) | (c) 2023 Eli Davis | Much of the method set and doc comments match upstream (`FromArray`, `Perpendicular`, `Round`, `CeilToInt`, `Midpoint`, `Fill`, …). Upstream uses `Vector[T]` with unexported fields; here it is `Of[T]` with exported `X`/`Y`. The rotation helpers (`RotateVector`, `MulRot`, `InvMulRot`) mirror Box2D's `b2Rot` functions (MIT, Erin Catto); this is not verified. `LICENSE` is the standard MIT text with the upstream copyright line. Upstream commit unknown. |
| `src/gamemath/doc.go`, `src/gamemath/mathex.go` | GONE author's gamemath library (github.com/igadmg/gamemath, assumed) | BSD (repository `LICENSE`) | The GONE Authors / Igor Karatayev | Module path and original license were not checked (the module is not in the local module cache). |
| `src/goex/**` (except `gobex`) | GONE author's goex library (github.com/igadmg/goex, assumed) | BSD (repository `LICENSE`) | The GONE Authors / Igor Karatayev | Imported in commit 848b9ba8d0. Module path and original license were not checked (the module is not in the local module cache). `goex/syncex/map.go` doc comments are copied from `sync.Map` (Go Authors, BSD). |
| `src/goex/mathex/mathex.go` (`Lerp`, `Normalize*`, `Remap`, `Wrap`) | probably raylib raymath, through github.com/gen2brain/raylib-go | zlib | (C) 2016 Milan Nikolic (gen2brain); raylib: Ramon Santamaria | The doc comments match raylib-go's `raymath.go` exactly. These are trivial one-line formulas. The GONE author should confirm whether they were copied; if they were, the zlib notice has to be kept. |
| `src/goex/gobex/**` | fork of encoding/gob | BSD (repository `LICENSE`) | The Go Authors | Go Authors headers are kept. `decode_any.go` and the `*Ex` encoder/decoder extensions are GONE additions. `saferio.go` is a copy of `internal/saferio` (Copyright 2022 The Go Authors), now attributed in its header. |
| `src/constraints` | golang.org/x/exp/constraints | BSD (repository `LICENSE`; same Go Authors BSD text as x/exp) | (c) 2021 The Go Authors | Same declarations as current x/exp (`Ordered = cmp.Ordered`, `//go:fix inline`). |
