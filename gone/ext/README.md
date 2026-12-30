# gone.ext

External annotation generators for GONE. This is a separate Go module, not part
of the GONE toolchain; `cmd/compile` does not import it.

```
sdk/        gone.ext/sdk: driver protocol, go list + go/types, JSON output,
            generated header, _gone_<gen>_ prefix for locals (D70)
internal/   codegen: the printer, names and errors gog and net share
gog/        the contract of the generated code; a package comment only, the
            code uses package ecs
gog/gen/    the gog generator: New/Construct/Init/Prepare/OnDispose, gog:"input"
            (entity templates on the item types, generated Go, no runtime contract)
net/        RPC runtime: RpcFunc, RpcFuncsMap, RpcTypeFuncsMap (Dispatch),
            Codec (CheckSchema), Remote/RemoteCaller,
            ErrStaleIds/ErrNoRpc/ErrNoCaller (D80, D90)
net/gen/    the net generator: rpc_ methods → params, ids continued along the
            base-entity chain, Rpc_SchemaHash, registration table (D72),
            Remote_<Entity> proxies
cmd/        gen (gog and net on one load of the packages), gog-gen, net-gen
```

The driver `gone` (`src/cmd/gone`) runs the generators and writes their files.
How it works, the protocol, the tags and their limits, and how to use
`gone.ext` in a module of your own (§8):
[`../doc/14.external-generators.md`](../doc/14.external-generators.md).

Build and test (GONE toolchain required):

```sh
export GOROOT=/path/to/gone
export PATH="$GOROOT/bin:$PATH"

cd gone/ext
GOPROXY=off GOSUMDB=off go test ./...
```
