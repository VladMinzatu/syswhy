# 0002: Own domain types and a service layer; IG stays in adapters

Status: accepted (2026-12-04)

## Context

syswhy will discover local containers, run tools (eBPF gadgets) against a
chosen scope, and show the data in the TUI; later also over an API and in a
Kubernetes deployment. IG (v0.x, no API stability promise) offers most of the
machinery: container discovery and enrichment (`pkg/container-collection`),
per-container filtering and event enrichment (`pkg/operators/localmanager`),
and running gadgets (`runtime/local`, `gadget-context`, `datasource`). Other
backends (bpftrace, built-in modules) won't produce IG's types.

## Decision

- **IG is an implementation detail of adapters.** IG types
  (`containercollection.Container`, `ContainerSelector`, `types.*Metadata`,
  `datasource.Data`, `params`, `api.GadgetInfo`) never appear in
  `internal/domain` or front ends.
- **`internal/domain/model` defines the core vocabulary**, pure:
  - `Tool` (`ToolID`, title, help, backend name): something that can be run.
  - `Scope`: what a run targets, declaratively: the whole host, or a set of
    `ContainerID`s; later namespaces and pod selectors. Adapters translate it
    (localmanager params locally, kubemanager or IG's remote runtime on k8s).
  - `Event`: a shared `Origin` (time, node, container, PID, comm) plus a
    typed, per-tool payload (`ExecData`, ...). `Origin.Node` exists from the
    start, empty locally, so going multi-node doesn't touch every consumer.
  - `Container` (ID, name, image, runtime, PID, start time, optional pod),
    added with discovery.
- **Typed payloads over generic rows.** The gadget set is curated (see 0001),
  and typed data lets the domain reason about events. Cost: a decoder and a
  view per tool. A generic row payload may be added later as a fallback for
  uncurated tools.
- **`internal/domain/service` is the service layer** that front ends (TUI,
  later an API) use. It owns concurrency and state: sessions (a tool running
  on a scope, with state, a bounded event buffer and change notification),
  and later the live container list. It defines the ports it consumes:
  - `Backend`: lists its tools and runs one on a scope, emitting events.
  - `ContainerSource`: existing containers, then `ContainerChange`s
    (added/removed; a model type, so fakes needn't import the service).
- **One IG `ContainerCollection` per process**, shared by the discovery
  adapter and the localmanager operator (`localmanager.NewLocalManager(cc,
  tc)`), so what the TUI lists and what gadgets target can't diverge.
- **Scopes in the IG adapter.** Container scope runs IG's localmanager on
  the shared collections, which filters in eBPF by the containers' mount
  namespaces; it selects by runtime container name, so the adapter maps IDs
  to names. Host scope runs without localmanager: in library mode
  (`NewLocalManager`) its host mode attaches a nil container and deadlocks
  (IG v0.58.1). Either way, the adapter attributes events to containers
  itself, by looking up the event's mount namespace in the collection.
- **Layout.** Front ends live under `cmd/` (the TUI in `cmd/syswhy/tui`);
  `internal/adapters` holds only implementations of domain ports. Fakes for
  ports live next to them (`internal/domain/service/servicetest`).

## Consequences

- Each tool needs a decoder from IG fields to its payload, unit-tested on a
  hand-built data source (as in 0001).
- Sessions never block on slow consumers: they keep the newest events in a
  bounded buffer, and consumers ask for the latest snapshot after a change.
  A slow consumer sees fewer intermediate states, not stale ones.
- Attribution by mount namespace misses a container's first events if they
  arrive before the collection has added it.
- Container discovery needs the runtime socket and host root mounted into
  the syswhy container (IG resolves socket paths under its host root). This
  is a requirement on any host, not an OrbStack limitation.
