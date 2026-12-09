# Documentation index

## Directory layout

```text
docs/
  README.md          Documentation entry point and ownership map
  architecture/      Module boundaries, sockets, room runtime and outbox mechanisms
  specifications/    Trip membership, route graph and tracking algorithm contracts
  operations/        Process/worker runbooks, tracking recovery and R2 setup
  development/       Documentation standards and implementation status
  prompt/            Historical plans and local development assets
  research/          Research context retained in place
  review/            Historical review records retained in place
  improvement/       Existing improvement proposals retained in place
  sql/               Existing SQL resources
  docs.go            Generated Swagger Go registration
  swagger.json       Generated API schema
  swagger.yaml       Generated API schema
```

Generated Swagger files stay at the root because generation and runtime paths
reference them. Feature-specific documentation remains beside its module.

## Standard module components

A layered feature normally groups `controller/`, `service/`, `repository/` and
`model/` in `module/<feature>/`. Request/response DTOs live under `model/request/`
and `model/response/`. Add `access/`, `integration/` and `worker/` only when the
feature needs those capabilities; they are not mandatory empty directories.

| Component | Responsibility | Boundary |
|---|---|---|
| Controller | Authentication context, bounded decoding, service invocation, HTTP error mapping | Keep domain decisions and persistence queries out of handlers |
| Service | Business rules and use-case orchestration | Consume narrow capabilities; new domain-service contracts do not require Gin or GORM |
| Repository | SQL/GORM, transaction binding, locking and projections | Implement the capabilities required by consumers |
| Model and DTOs | Persistence representation and explicit wire shapes | Do not serialize persistence associations as an API contract |
| Access facade | Provider-owned cross-module capabilities | Keep provider validation/permissions with the owner |
| Integration adapter | Consumer-side translation | Map provider results/errors into the consuming module's contracts |
| Worker | Scheduled or queued background orchestration | Consume focused capabilities and receive a process-owned context |
| Module constructor | Local dependency assembly and route aggregation | Bind infrastructure adapters without making services construct their dependencies |

## Consumer-Defined Interfaces

The component that needs a capability defines the Go interface it consumes.
A repository, storage client or cross-module adapter implements that interface
implicitly; it does not dictate a large interface containing everything it can do.
The service receives the implementation through constructor injection or a
transaction callback. Runtime calls follow the injected implementation while
the consumer's compile-time dependency stays on its own contract.

For example, Poll defines `PollRecords` for local persistence and
`ConversationContext` for its chat integration. Its repository satisfies the first;
its `ConversationAdapter` consumes Conversation's public `access/PollContext`
and satisfies the second. An access facade is the provider API; an integration
adapter translates that API for a particular consumer. Another use case is
Conversation's `PollCardReader`, implemented by its own Poll card adapter.

The [module boundaries and interface guide](architecture/module-boundaries.md)
is canonical for dependency direction, transaction binding, examples and current
legacy exceptions. These conventions describe the pattern used by the newer
modules, not a claim that every existing service is free of provider/model imports.

## Workers and server wiring

[`cmd/server/run/run.go`](../cmd/server/run/run.go) is the server composition root:
it creates shared infrastructure, constructs modules/adapters, injects lifecycle
capabilities, starts background runners, and registers routes. Local composition
is delegated to `poll.NewPollModule`, `social.NewSocialModule` and controller
constructors; the server does not construct every repository itself.

The server hosts Asset cleanup, Poll deadlines, outbox dispatch/retention and
Tracking checkpoint/redirect coordination. `go run . worker` is specifically the
separate Tracking redirect executor, not a universal runner for every `worker/`
package. Worker dependencies use consumer-defined interfaces too. See the
[wiring map](operations/runtime.md#server-composition-and-wiring) and
[worker inventory](operations/runtime.md#worker-inventory) for concrete instances,
hosts, schedules, ownership and shutdown behavior.

## Canonical ownership

- [Repository overview and setup](../README.md): entry points, infrastructure and navigation.
- [Module boundaries and Consumer-Defined Interfaces](architecture/module-boundaries.md): layer responsibilities, provider access APIs, consumer adapters and transaction binding.
- [Conversation](../module/conversation/README.md): durable chat REST, ordering, retries and Poll card integration.
- [Chatting sockets](architecture/chatting.md): chat/personal wire protocol, admission and local eviction. [Module navigation](../module/chatting/README.md).
- [Realtime runtime](architecture/realtime.md): generic room lifecycle and backpressure; not a database conversation.
- [Outbox](architecture/outbox.md): cross-module event claims, fencing, handoff and replay retention.
- [Asset](../module/asset/README.md): persistent upload/claim/deletion lifecycle and parent authorization.
- [Object storage](../module/objectStorage/README.md): adapter boundary; [R2 setup](operations/r2-media.md) owns bucket/CORS and avatar/cover operations.
- [Social](../module/social/README.md): publishing, interactions, follow policy and feed queries.
- [Poll](../module/poll/README.md): text ballots, deadlines and frozen results.
- [Trip membership](specifications/trip-members.md) and [route planning](specifications/trip-route.md): existing Trip domain specifications.
- [Tracking deviation](specifications/tracking-deviation.md), [tracking streams/recovery](operations/tracking-streams.md): algorithm and distributed work specifications. These retain their existing ownership.
- [Runtime operations](operations/runtime.md): starting, observing and recovering processes.
- [Implementation status](development/implementation-status.md): implemented scope versus deferred work.
- [Authoring standard](development/documentation-standards.md): templates, evidence, terminology and diagrams.

## API and development assets

[OpenAPI JSON](swagger.json) and [YAML](swagger.yaml) are generated from handlers. The running UI is `/docs/public`; regenerate using `go generate .`. [Local playground](prompt/r2-upload.html) and its [Node proxy](prompt/social-test-server.mjs) exercise Social media and Polls. [Realtime simulator](../internal/test-realtime/README.md) retains its own operational instructions.

## Audit scope and historical context

This documentation update verifies the current `main` implementation, including V16 and text Polls. Root navigation, Conversation/Chatting integration, Asset/storage, Social, Poll, outbox and process operations are affected. Trip graph algorithms, Tracking thresholds, authentication, maps, groups, friendship and mail implementation are not changed by this increment; their existing specifications and source remain authoritative in their scope.

Older plans in `prompt/`, and research/review notes, are retained as historical context. In particular, the Social/chat proposal includes unimplemented inspection, final-key promotion, Message media and destination polls; its phase numbering and table/endpoint totals are not a current implementation inventory. The old `00-conventions.md` describes unrelated order/voucher terminology and must not be used as Road2D's module layout. See implementation status for verified gaps.

## Audit disposition

| Documentation | Disposition | Evidence or reason |
|---|---|---|
| Root README | Rewrite overview | `cmd/root.go`, server wiring, Compose, migration registry |
| Asset/Social/Poll README | Standardize and correct | Models, services, projections, V14–V16 and worker code |
| Conversation README | Add canonical durable-chat contract | Controller registration, Message service, replay and Poll adapter |
| Chatting/ObjectStorage README | Add ownership/navigation | Existing socket and R2 specifications remain canonical |
| Chatting/Outbox/R2 specifications | Amend affected integrations | Poll event whitelist and independent Asset cleanup |
| Trip route graph input | Consolidate from root | `BranchGraph`, `BuildTripBranches`, request DTO; algorithm behavior unchanged |
| Operations | Consolidate runtime/seeding details | Server, redirect worker, seed commands, Docker and environment loaders |
| Tracking and membership specifications | Keep | Unrelated to this publishing/Poll documentation increment |
| Prompt/research/review Markdown | Preserve historical context | Proposals do not override current source or canonical contracts |
| Generated Swagger, SQL, simulator assets | Keep unchanged | No production/API schema change in this documentation task |
