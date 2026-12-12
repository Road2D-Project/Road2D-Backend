# Module boundaries and Consumer-Defined Interfaces

## Context and scope

This document owns the shared module/interface design used by the current Poll,
Social and Conversation integrations. Domain contracts remain in their module
README files. It is a contributor guide backed by source, not a claim that all
legacy modules follow an enforced architecture framework.

## Components and dependency direction

```text
module/<feature>/
  controller/           RegisterRoutes and Handle<Action> HTTP boundaries
  service/              Use cases and consumer-defined capabilities
  repository/           Database implementations, locks and query projections
  model/                Persistence entities
    request/            Input DTOs
    response/           Explicit output DTOs
  access/               Optional public provider facade
  integration/          Optional consumer-side adapters
  worker/               Optional background orchestration
  <Feature>.go          Optional module assembly and registration
```

Keep HTTP parsing, identity extraction and HTTP status mapping in controllers.
Keep policy and orchestration in services. Repositories implement database
operations; they do not decide how another module's HTTP error should be rendered.
Infrastructure assembly belongs in a module/controller constructor and the process
composition root, not inside a domain service method.

Services define only the capabilities needed by their use cases. Multiple narrow
interfaces can be implemented by one transaction-bound repository. This avoids
forcing every consumer or test stub to implement an entire module's API. It does
not require an interface for every concrete type or a separate implementation
when a direct internal call is sufficient.

```mermaid
flowchart LR
    Controller[Controller] --> Service[Service use case]
    Service --> Contract[Consumer-defined interface]
    Repository[Repository] -. implements .-> Contract
    Adapter[Integration adapter] -. implements .-> Contract
    Adapter --> Access[Provider access facade]
    Access --> Provider[Provider-owned validation and persistence]
    Composition[Composition root] --> Repository
    Composition --> Adapter
    Composition --> Service
```

Solid edges describe calls or assembly. Dashed edges describe interface
implementation; implementing an interface is not another runtime hop. Go method
sets provide implicit satisfaction. Compile-time assertions near adapters help
catch a result type mismatch without introducing a registration framework.

## Local layer example: Poll persistence

[`service/PollTransaction.go`](../../module/poll/service/PollTransaction.go)
declares `PollRecords`, `OptionRecords` and `VoteRecords`. `PollService` calls those
capabilities through `PollWrite`. The concrete
[`PollRepository`](../../module/poll/repository/PollRepository.go) implements them.
`PollService` neither imports GORM nor chooses how the transaction is opened.

The binding sequence is:

1. `poll.NewPollModule` constructs the repository and passes `records.Transaction`
   plus the read capability to `NewPollService`.
2. The repository opens/retries a database transaction and constructs its
   Conversation adapter using that transaction handle.
3. It locks the Conversation scope and passes transaction-bound capabilities to
   the service callback.
4. The callback validates/mutates domain state and appends its event before commit.

Passing the outer DB into a callback's adapter would escape the transaction;
an interface alone provides no atomicity. The same handle and database-only
callback are what preserve the transaction boundary.

## Cross-module example: Poll consumes Conversation

Poll defines `ConversationContext`, its own `ConversationScope` and `PollMessage`.
[`ConversationAdapter`](../../module/poll/integration/ConversationAdapter.go)
accepts a `ConversationSource` exposing Conversation's public types and maps those
types/errors to Poll's contract. The provider facade is
[`conversation/access/PollContext.go`](../../module/conversation/access/PollContext.go).
Conversation owns membership/ordering/message writes; Poll owns options and ballots.

```mermaid
sequenceDiagram
    participant Poll as PollService
    participant Tx as PollRepository transaction
    participant Adapter as ConversationAdapter
    participant Access as Conversation access facade
    participant DB as PostgreSQL
    Poll->>Tx: Run use-case callback
    Tx->>DB: Begin transaction
    Tx->>Adapter: LockConversation using bound handle
    Adapter->>Access: Provider capability
    Access->>DB: Lock Trip, member and Conversation
    Tx->>Poll: Supply PollWrite capabilities
    Poll->>Adapter: Publish message or append invalidation
    Adapter->>Access: Map consumer call to provider API
    Access->>DB: Persist message or event in same transaction
    Tx->>DB: Commit or roll back
```

The reverse read dependency uses a different contract:
[`conversation/service/PollCardReader.go`](../../module/conversation/service/PollCardReader.go)
defines the card projection that Conversation consumes. Its
[`PollCardAdapter`](../../module/conversation/integration/PollCardAdapter.go)
maps authorized Poll results into Conversation's `PollCard` DTO. It is not the
same adapter or interface as Poll's write-side Conversation dependency. Message
history and the subsequent card projection are separate reads, not one transaction.

## Cross-module example: Social consumes Trip and Asset

Social's `ContextLinks` and `PostContextReader` contracts describe its own write
validation/read projections. `TripAdapter` calls the Trip-owned public access API
and maps errors/cards. Repositories do not import the Trip access package directly.
[`Social.go`](../../module/social/Social.go) creates the provider facade and adapter
from the transaction/snapshot handle supplied to each factory.

For media, Social's relation repositories consume `ContentAssetStore` through
`AssetAdapter`; Asset's `access/ContentAssets` retains ownership/status/claim checks.
The read direction is reversed when Asset signs a claimed attachment:
Asset consumes `AttachmentReadAuthorizer`, and the server injects a composite of
Social's `AssetReadAuthorizer` and Conversation's `AssetAuthorizer`. Trusted relation rows and parent visibility determine access;
client `referenceId` or namespace values do not become authorization grants.

Conversation similarly defines `service/MessageAssets`; its `AssetMediaAdapter`
consumes Asset's facade rather than importing Asset tables into Message logic.
Asset consumes `MessageUploadAuthorizer` to validate Conversation reservations.
These opposite read/write directions use narrow injected interfaces, with no
service import cycle. Claims require READY; processing and final-key ownership
remain inside Asset. See [Asset](../../module/asset/README.md) for lifecycle rules.

## Worker contracts and process ownership

A worker is an orchestrator, not automatically an executable. Poll's
`DeadlineWorker` consumes `DeadlineReader` and `ExpiredPollCloser`; the module
constructor supplies its repository and service. Asset's `CleanupWorker` consumes
`CleanupRecords` and `ObjectDeleter`; the server supplies its repository and storage
client. Asset's `ProcessingWorker` consumes `ProcessingRecords`, `ProcessingStorage`
and `MediaInspector`; the server injects the Asset repository, shared R2 client and
inspection implementation. These workers need neither Gin nor a live room.

The process that starts a runner owns its context and shutdown wait. Database
state/leases preserve pending work where implemented; a goroutine alone provides
no restart durability. Domain transactions persist intent before external I/O.
The [runtime wiring map](../operations/runtime.md#server-composition-and-wiring)
identifies which runners belong to the API and which belong to `cmd/worker`.

## Current constraints and contributor rules

- Use descriptive capability names and signatures owned by the caller. Keep
  provider-specific DTO/error translation in the consumer adapter.
- An `access/` package exposes provider capabilities; it is not a bypass around
  provider permission checks. Transaction binding does not replace authorization.
- Do not pass a naked GORM handle through a new domain-service interface merely
  to let that service query another module's tables. Infrastructure factories can
  accept a handle to build bound capabilities.
- Do not claim that all services already satisfy this convention. Existing
  `conversation/service/ChatTransaction.go` references Trip models and repository
  projection types. Persistence models also contain cross-module GORM associations.
  These are existing dependencies, not an invitation to silently refactor code
  during documentation work.
- Interface boundaries do not establish distributed transactions or exactly-once
  delivery. Read the owning module's transaction, retry and lifecycle contract.

## References

[Poll assembly](../../module/poll/Poll.go),
[Social assembly](../../module/social/Social.go),
[Chat controller assembly](../../module/conversation/controller/ChatController.go),
[Asset consumer contract](../../module/asset/service/MediaAssetService.go),
[deadline worker](../../module/poll/worker/DeadlineWorker.go),
[cleanup worker](../../module/asset/worker/CleanupWorker.go),
[server composition](../../cmd/server/run/run.go).
