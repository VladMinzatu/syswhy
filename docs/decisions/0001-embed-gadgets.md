# 0001: Embed gadgets in the syswhy binary

Status: accepted (2026-12-03)

## Context

syswhy runs eBPF tools through Inspektor Gadget (IG) as a Go library
(`internal/adapters/ig`, IG v0.58.1). IG gadgets are OCI images: eBPF
programs plus metadata, optionally Wasm. IG's own gadgets are published on
ghcr.io, signed with IG's cosign key. We will also write gadgets of our own,
built with `ig image build`.

Three ways to get gadgets to the runtime were considered:

- **Pull all:** IG's and our gadgets come from registries, pulled at runtime
  and verified with cosign. One code path, gadgets released independently of
  the binary. Costs: a long-lived signing key in CI (IG verifies only cosign
  public keys or notation certificates, not keyless), runtime network access,
  possible drift between binary and gadget unless pinned by digest, and a
  dev-only path (local registry or local store) to run gadgets that aren't
  pushed yet.
- **Embed all:** every gadget is inside the binary as an OCI layout. One code
  path, offline, binary and gadgets always match, no signing key. Costs:
  binary size, a gadget build stage, and changing a gadget means rebuilding
  the binary.
- **Hybrid** (pull IG's, embed ours): two code paths and two trust models;
  rejected.

Prototyped both pull and embed with `trace_exec`; both work.

## Decision

Embed all gadgets, IG's and ours, in the binary as one OCI layout, and run
them via `gadgetcontext.WithOrasReadonlyTarget`. All IG imports stay in
`internal/adapters/ig`.

We target arm64 only for now.

## How it works

- `go.mod` pins the IG module. The Dockerfile reads its version, so the Go
  module, the `ig` CLI used at build time, and the gadget image tags stay in
  lockstep. `igVersion` in `runtime.go` repeats it for `gadgetRef`; a unit
  test checks they match.
- `gadgets/upstream.txt` lists IG gadgets as `<name>@<digest>`.
  `gadgets/build.sh` (Dockerfile `gadgets` stage) pulls
  `ghcr.io/inspektor-gadget/gadget/<name>:<IG version>`, fails on a digest
  mismatch, runs `ig image verify` (`ig image pull` alone doesn't verify),
  and exports everything into one OCI layout.
- The `build` and `integration-build` stages bind-mount that layout over
  `internal/adapters/ig/oci/`, which `//go:embed` picks up. The checked-in
  directory holds only `.gitkeep`; unit tests don't need gadgets.
- IG doesn't verify signatures of images from an explicit target, so trust
  is established at build time: verified pull plus pinned digest. Our own
  gadgets need no signing.

## Procedures

Add an IG gadget:

1. Add `<name>@<digest>` to `gadgets/upstream.txt`. To get the digest, put
   in any value and run `make build`: it fails printing the real one.
2. Check whether the gadget relies on a Go operator compiled into the host
   (e.g. `top_process` needs the `process` operator). If so, import and
   initialize it, or the gadget runs silently with no output. Plain eBPF
   tracers don't. Gadgets with a Wasm layer need the wasm operator, which is
   already imported.
3. In `internal/adapters/ig`, add a method that calls
   `t.run(ctx, gadgetRef("<name>"), onInit)` and subscribes a decoder to the
   gadget's data source (see `exec.go`).
4. Test: decoder unit tests on a hand-built data source, and an integration
   test that triggers an event and expects to observe it.

Bump IG:

1. Bump the module in `go.mod` and `igVersion`.
2. Re-copy IG's `replace` directives from its `go.mod` into ours.
3. Re-pin every digest in `upstream.txt` (each build failure prints the new
   one), then run `make test` and `make test-integration`.

Add a gadget of our own (not yet wired up; proven in an earlier spike):

1. Put its source in `gadgets/<name>/` (`program.bpf.c`, `gadget.yaml`).
2. Add a Dockerfile stage `FROM` IG's `gadget-builder:<IG version>` running
   `ig image build --local` (about 30 s, no Docker-in-Docker), for arm64.
3. Export it into the same OCI layout under our own reference (e.g.
   `syswhy/<name>:<version>`), and run it like IG's gadgets with that
   reference.

## Consequences

- One self-contained binary: no registry access, image store or volume at
  runtime; works with `--network none`.
- Building needs network access to ghcr.io; BuildKit caching keeps rebuilds
  fast.
- Binary size grows 1:1 with gadgets. Measured: base binary about 89 MiB;
  with `trace_exec` (5.9 MB, of which 2.6 MB is Wasm) 94.8 MiB. Earlier
  measurements of other gadgets: `trace_open` 0.9 MB, `profile_cpu` 0.2 MB,
  `top_process` 0.02 MB.
- IG's archives contain amd64 and arm64; we ship both but test only arm64.
  Stripping amd64 is an option if size matters.
- Changing a gadget means releasing a new binary.
- IG is v0.x with no API stability promise; the library path we use was
  unchanged from v0.45 to v0.58.
