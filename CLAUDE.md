# syswhy

TUI cockpit for observability on a single Linux node: it manages observability
"tools" implemented by various backends (Inspektor Gadget, bpftrace, built-in
modules) and shows what eBPF programs are loaded. Primarily an integration
project; our own modules may come later. Go + Bubble Tea.

Current state: the TUI lists the node's Docker containers and traces execs
(`trace_exec`) host-wide or in a chosen container, attributing events to
containers; all through IG. Domain and service layer: see
docs/decisions/0002.

## Working agreement

- **Never commit, push, or create branches.** Leave all changes uncommitted in
  the working tree; the user reviews, commits, and pushes.
- Work in **vertical slices**: one user-visible capability, end to end. A slice
  may span several **phases**; each phase is one small, reviewable change that
  builds and passes tests on its own. Stop after each phase for review.
- Plan before implementing a slice; keep the plan short.
- The process is deliberately minimal and evolves. Propose changes to this file
  when something causes friction, rather than adding process up front.

## Architecture (hexagonal, DDD-style)

```
cmd/syswhy/               wiring only: build adapters and the service, start
                          the TUI
cmd/syswhy/tui/           Bubble Tea front end; drives domain/service
internal/domain/model/    domain types and logic; pure
internal/domain/service/  domain services: sessions, state, concurrency;
                          defines the ports (e.g. Backend) and fakes for
                          them (servicetest/)
internal/adapters/        implementations of domain ports only (e.g. ig/);
                          no front ends
```

- Dependencies point inward: cmd -> adapters -> domain/service ->
  domain/model. Never the reverse.
- `internal/domain` imports no IG, TUI, or OS packages.
- IG types stay inside `internal/adapters/ig` (see docs/decisions/0002).
- Ports are defined by the consumer, kept small.
- Every port gets a fake for tests.

## Tests

- Everything testable gets tests, written alongside the code in the same phase.
- domain: plain unit tests.
- TUI: test the Bubble Tea model's `Update`/`View` directly.
- Adapters touching the kernel/host: integration tests run in the privileged
  container.

## Build & run (Docker only)

Dev target for now: arm64, Docker via OrbStack on macOS. The product targets
real modern Linux hosts: never design around OrbStack limitations; flag them
explicitly instead.

Known OrbStack limitations:

- `--pid=host` gives Docker's PID namespace, which is nested: eBPF reports
  PIDs from the kernel's initial namespace, so they don't match `/proc` in
  the container. Tests checking PIDs run only in the initial namespace.

No host Go toolchain is assumed. All builds and tests run in Docker; the
Makefile is a thin wrapper over `docker build`/`docker run`.

- `make test` - run tests (Dockerfile `test` stage)
- `make build` - build the runtime image
- `make run` - run the TUI on the current Docker host (privileged)
