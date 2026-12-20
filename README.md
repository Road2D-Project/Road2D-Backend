# Road2D Backend

## Overview

Road2D manages Trip membership, branched ride planning and live group tracking, with durable Trip chat, text Polls and Social publishing. PostgreSQL owns durable state; WebSocket rooms coordinate live sessions without replacing database records. Current scope and deferred features are separated in [implementation status](docs/development/implementation-status.md).

## Technology Stack

Go 1.26 (`go.mod`), Gin, GORM/PostgreSQL, Redis, Gorilla WebSocket, S3-compatible Cloudflare R2 and Cobra. Goong supplies routing/place operations; SerpApi supports map searches. Docker builds the unified binary; Compose supplies PostgreSQL 18 and Redis 7. Exact dependency versions are in [go.mod](go.mod).

## Getting Started

Install the Go version declared in `go.mod`. Copy [.env.example](.env.example) to `.env` and supply database/Redis settings and three distinct JWT secrets of at least 32 bytes. Nonempty existing process environment takes precedence over `.env`; `DB_URL`/`REDIS_URL` override separate connection fields. Do not commit real credentials.

```sh
go mod download
go run . migrate
go run . server
```

Run `go run . worker` in a separate terminal for Tracking redirects. HTTP defaults to `:8080`; `HTTP_ADDR` takes precedence over `PORT`. Without configured PostgreSQL the API can start, but durable features are not usable. `/health` checks PostgreSQL/Redis reachability, not worker progress.

For Docker, start infrastructure with `docker compose up -d postgres redis`, migrate using matching host connection settings, then run `docker compose up --build app worker`. Compose does not automatically migrate or forward R2 configuration; see [runtime operations](docs/operations/runtime.md) before enabling media.

## System Architecture

The codebase is organized as feature modules sharing PostgreSQL and in-process composition. The redirect executor is a separate runtime process, not a separate owner of domain data.

```mermaid
flowchart LR
    Client[HTTP and WebSocket clients] --> API[Gin server]
    API --> Modules[Trip Conversation Poll Social Asset]
    Modules --> PG[(PostgreSQL)]
    API --> Rooms[Realtime and Chatting rooms]
    PG --> Outbox[In-process outbox dispatcher]
    Outbox --> Rooms
    API --> Redis[(Redis)]
    Redis --> Worker[Separate redirect worker]
    Worker --> Goong[Goong routing]
    Worker --> PG
    Worker --> Redis
    Client --> R2[Private R2 bucket]
    Modules --> R2
```

Client-to-R2 traffic uses signed direct PUTs. Modules-to-R2 traffic includes signing/HEAD/deletion; permanent content authorization remains in the owning API. PostgreSQL outbox claims do not provide distributed socket routing.

## Repository Structure

```text
main.go                 Unified Cobra entry point and Swagger generation
cmd/                    Server, redirect worker, migration and seeding entry points
module/                 Feature controllers, services, repositories and models
middleware/             Authentication, rate limits, request logging and cache
utils/                  Shared base types, enums and validation helpers
internal/seed/          Domain seeding implementation
internal/test-realtime/  Standalone simulation clients
docs/                  Canonical system contracts, operations and generated API
```

## Module Design

- **Trip** owns membership, draft/route branches, pins and persisted route snapshots. [Membership](docs/specifications/trip-members.md) and [planning](docs/specifications/trip-route.md) own those specifications; Location, Destination, Leg and Travel are distinct concepts.
- **Tracking / Realtime** own ride coordination and generic room execution respectively. [Deviation](docs/specifications/tracking-deviation.md), [streams/recovery](docs/operations/tracking-streams.md) and [room runtime](docs/architecture/realtime.md) retain their technical detail.
- **Conversation / Chatting** separate durable messages/read state from sockets and current-access delivery. [Conversation](module/conversation/README.md) owns REST; [Chatting](docs/architecture/chatting.md) owns the wire contract.
- **Poll** owns text candidates, single-choice ballots, deadlines and frozen results through Conversation consumer capabilities. [Poll](module/poll/README.md).
- **Social** owns Post/Comment, reactions, private bookmarks, directed follows and visibility-filtered feeds. Trip attachments do not grant Trip access. [Social](module/social/README.md).
- **Asset / ObjectStorage** separate persistent claim/cleanup/authorization from storage-key operations. [Asset](module/asset/README.md), [adapter](module/objectStorage/README.md), [R2 setup](docs/operations/r2-media.md).
- **Share/outbox** owns fenced acquisition and retention; producers append events in their domain transactions and Chatting performs live handoff. [Outbox](docs/architecture/outbox.md).
- **Authentication** owns accounts, editable [user profiles](module/authentication/README.md), JWT/session invalidation and avatar identity. **Group** and **Friend** own their distinct social relationships; friendship does not imply a Social follow or Trip membership. See their [controllers](module/authentication/controller), [Group](module/group) and [Friend](module/friend).
- **Maps** wraps provider requests/quota and routing integrations. **Mail** owns transactional email delivery/templates. **Share** owns configuration, migration and shared infrastructure. See [Maps](module/maps), [Mail](module/mail) and [Share](module/share).

## Runtime Processes

`server` hosts API/rooms, outbox dispatch/retention, checkpoint persistence, redirect publication/results, Asset cleanup and Poll deadlines. `worker` consumes Tracking redirect jobs. `migrate` applies schema changes; `seeder` supplies registered data generation commands (`go run . seeder --help`). Standalone equivalents live in `cmd/server`, `cmd/worker`, `cmd/migrate` and `cmd/cli`. Scheduling, shutdown and recovery are canonical in [runtime operations](docs/operations/runtime.md).

## Database and Migrations

GORM models own tables; [Migrate.go](module/share/configuration/Migrate.go) registers them. The [version registry](module/share/configuration/version/Steps.go) runs pre-model repairs, AutoMigrate, then post-model constraints/backfills. There is no once-only migration ledger: steps rerun and must remain idempotent. Current post-model work includes chat constraints, outbox replay lifecycle, Social invariants, Asset cleanup and V16 text Poll constraints. Migration is a separate command, not an API startup side effect.

## API Documentation

REST uses `/v1`; handler annotations generate [OpenAPI JSON](docs/swagger.json) and [YAML](docs/swagger.yaml). The running UI is `/docs/public`. `go generate .` uses Swag v1.8.12 matching the runtime dependency and regenerates Go/JSON/YAML; do not substitute a newer global CLI or hand-edit generated artifacts. Module contracts contain permission-aware inventories rather than duplicate complete schemas. Maps playground routes require `X-Playground-Key`, configured by `GOONG_PLAYGROUND_KEY`. Chat sockets are `/v1/realtime/me` and `/v1/realtime/conversations/:conversationId`; Tracking uses `/v1/realtime/rooms/:roomId`.

## Development and Testing

```sh
go build ./...
go test ./...
```

PostgreSQL integration checks are opt-in through `ROAD2D_TEST_POSTGRES_DSN`; they create disposable schemas. Do not point tests at application data. Existing tests cover database constraints/migration reruns, concurrent mutations and deadlines, authorization, replay and worker retries. They do not establish that a real R2 bucket or deployment is configured correctly.

The [Social/Poll playground](docs/prompt/r2-upload.html) runs through `node docs/prompt/social-test-server.mjs`; [Realtime simulators](internal/test-realtime/README.md) have their own commands. Keep generated clients and fixture credentials out of production configuration.

## Documentation Index

[Canonical owners and historical context](docs/README.md), [documentation standard](docs/development/documentation-standards.md), [runtime operations](docs/operations/runtime.md), [implementation status and limitations](docs/development/implementation-status.md).
