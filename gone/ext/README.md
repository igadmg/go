# gone.ext

External annotation generators for GONE. This is a separate Go module, not part
of the GONE toolchain; `cmd/compile` does not import it.

```
sdk/        gone.ext/sdk: driver protocol, go list + go/types, JSON output,
            generated header, _gone_<gen>_ prefix for locals (D70)
gog/        runtime contract for generated code (Init/Prepare/Defer)
gog/gen/    the gog generator: New/Construct/Init/Prepare/Defer, gog:"input"
            (entity templates on the item types, generated Go, no runtime contract)
net/        RPC runtime: RpcFunc, RpcFuncsMap, RpcTypeFuncsMap (Dispatch),
            Codec (CheckSchema), Remote/RemoteCaller, ErrStaleIds/ErrNoRpc (D80)
net/gen/    the net generator: rpc_ methods → params, ids continued along the
            base-entity chain, Rpc_SchemaHash, registration table (D72)
cmd/        gen (gog and net on one load of the packages), gog-gen, net-gen
```

The driver (`src/cmd/gone`) materializes every `.gone` package with
`-gone-materialize` and gives the generators a plain-Go package plus an
overlay and export data for `go/types`. Generators return files as JSON; the driver
validates and writes them.

Build and test (GONE toolchain required):

```sh
export GOROOT=/path/to/gone
export PATH="$GOROOT/bin:$PATH"

cd gone/ext
GOPROXY=off GOSUMDB=off go test ./...
```

Use it from a module with a `gone.ext` file:

```json
{
  "generators": [
    {"name": "gen", "tool": "gone.ext/cmd/gen", "generators": ["gog", "net"]}
  ]
}
```

(`gone.ext/cmd/gog-gen` and `gone.ext/cmd/net-gen` run one generator each,
with a configuration entry `{"name": "gog", "tool": "gone.ext/cmd/gog-gen"}`
apiece.)

and a module requirement for the generator (a `tools.go` with a `tools` build
tag keeps it through `go mod tidy`):

```go
//go:build tools

package demo

import _ "gone.ext/cmd/gen"
```

Then `gone generate` / `gone build` / `gone test`.

Contracts and limitations are in
[`../doc/14.external-generators.md`](../doc/14.external-generators.md).
