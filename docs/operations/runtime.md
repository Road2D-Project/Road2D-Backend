# Runtime operations

## Processes and startup

The unified Cobra entry point loads `.env` through `share.LoadDotEnv`; nonempty existing environment variables take precedence. Standalone entry points are also available under `cmd/`. Run the migration command before API/worker startup; the API does not automatically migrate.

```sh
go run . migrate
go run . server
# Separate terminal or container:
go run . worker
```

PostgreSQL and Redis are required for a fully functional deployment. Server startup permits an unconfigured database but that does not make durable endpoints healthy. The redirect worker requires both. Set three distinct JWT secrets of at least 32 bytes; startup validates them before database connection. See [environment template](../../.env.example), [server wiring](../../cmd/server/run/run.go) and [worker entry point](../../cmd/worker/run/run.go).

## Server composition and wiring

[`cmd/server/run/run.go`](../../cmd/server/run/run.go) assembles process-scoped
instances. The following map describes the current code rather than a dependency
injection container or an independently deployed service per module.

| Wiring site | Instances and connection | Ownership |
|---|---|---|
| Startup | JWT secret validation, Redis and PostgreSQL configuration, Gin router and middleware | Server lifetime |
| Provider setup | Shared authentication middleware, token bucket, Goong/Serp quota clients | Injected into feature constructors |
| Tracking setup | Hub plus checkpoint repository/writer, redirect publisher and owner-specific results consumer | `Tracking.RecoveryDependencies` receives these instances |
| Chat setup | Conversation repository, summary service, Chatting hubs and `AccessLifecycle` | Current access/summary reads and live socket coordination |
| Poll setup | `poll.NewPollModule` plus `conversation/integration.NewPollCardAdapter(pollModule)` | Poll builds its local transaction adapters/service/worker; Chat REST receives the card reader |
| Outbox setup | `outbox.NewRepository` → `chatting.NewDelivery(chatAccess, conversationReads)` → dispatcher | Dispatcher consumes the handler; repository also runs retention |
| Storage/Asset setup | Shared storage client, Asset repository, media inspector → processing and cleanup workers | Asset GET receives composite Social/Conversation authorizers; Message uploads check current membership |
| Social setup | `social.NewSocialModule` receives DB, auth, JWT secret, limiter and storage signer | Module creates transaction-bound Trip/Asset factories and six submodule controllers |
| Lifecycle injection | Authentication and Trip controllers receive `WithAccessLifecycle(chatAccess)` | Access-changing operations coordinate with local Chatting eviction |
| Route registration | `share.RouterRegistrar` instances register under `/v1` | Server owns mounting; constructors retain local wiring responsibility |
| HTTP serving | `http.Server`, signal context, shutdown/serve channels | Server process owns admission and shutdown |

`conversationReads` supplies summaries to Chatting admission/delivery; the separate
Chat REST controller constructs its own read service and receives
`WithPollCards(pollCards)`. Do not assume those two read services are the same
object or that every summary query loads a Poll card.

```mermaid
flowchart TD
    Run[Server Run] --> DB[Shared database]
    Run --> Storage[Shared storage client]
    Run --> Chat[Chatting hubs and AccessLifecycle]
    DB --> Poll[Poll module assembly]
    Poll --> Cards[Conversation PollCardAdapter]
    Cards --> REST[Chat REST controller]
    Chat --> Delivery[Chatting Delivery]
    DB --> Outbox[Outbox repository]
    Outbox --> Dispatcher[Outbox dispatcher]
    Delivery --> Dispatcher
    Storage --> Asset[Asset cleanup and processing workers]
    DB --> Asset
    Run --> Social[Social module assembly]
    Run --> Authorizer[Social and Conversation Asset authorizers]
    Authorizer --> AssetHTTP[Asset HTTP controller]
    Storage --> AssetHTTP
```

Edges identify assembled dependencies, not a runtime request flow; `Run`
constructs the authorizer directly rather than obtaining it from the Social
module instance. For interface
ownership and transaction-bound factories, use the
[module boundaries guide](../architecture/module-boundaries.md).

### Starting and stopping background runners

The dispatcher has a dedicated `dispatchCtx` and completion channel. Checkpoint
writer, redirect publisher, redirect results consumer and outbox retention share
`workerCtx` and a `sync.WaitGroup`. Asset cleanup and Poll deadlines also receive
`workerCtx`, but use separate completion channels and deferred waits. Asset processing also has its own completion channel and deferred cancellation/wait.

On the normal serving path, signal cancellation initiates bounded HTTP shutdown.
When `Run` returns, deferred functions execute in reverse registration order:
the Poll and Asset deferred waits cancel the shared worker context before the
earlier dispatcher/hub cleanup defer runs. That earlier defer stops dispatch,
waits within its deadline, closes hubs, waits for the grouped runners and attempts
a final checkpoint flush. Do not describe this as an enforced global ordering
that drains every worker before every hub or guarantees external completion.

The separate [`cmd/worker/run/run.go`](../../cmd/worker/run/run.go) constructs a
different process: DB and Redis clients, provider quota, Goong redirect service,
result repository, and `RedirectWorker.Run`. It does not start the API's Asset,
Poll or outbox runners.

## Worker inventory

| Process or worker | Host | Trigger | Responsibility | Dependencies |
|---|---|---|---|---|
| HTTP and WebSocket API | server | HTTP/upgrades | Authenticated REST and process-owned rooms | PostgreSQL, Redis, optional providers/R2 |
| Outbox dispatcher | server | Ready rows; 250 ms idle poll | Claim, handoff, complete/retry | PostgreSQL and Chatting |
| Outbox retention | server | Every minute | Prune dispatched rows older than seven days; advance replay floor | PostgreSQL |
| Asset cleanup | server | Startup and every minute | Expire unclaimed uploads; delete eligible objects | PostgreSQL and R2 |
| Asset processing | server | Startup and every two seconds | Lease, copy to unique final key, inspect and adopt READY or reject/retry | PostgreSQL, R2, local temp space, ffprobe for audio/video |
| Poll deadlines | server | Startup and every five seconds | Freeze eligible results for due OPEN Polls | PostgreSQL |
| Checkpoint writer | server | One-second flush ticker | Persist queued checkpoint work | PostgreSQL |
| Redirect publisher/results consumer | server | Tracking work/results streams | Bridge owner-specific redirect work and completion | Redis and PostgreSQL |
| Redirect executor | separate `worker` | Redis consumer group | Compute Goong redirects and persist results | Redis, PostgreSQL, Goong |

Checkpoint production in Tracking defaults to five seconds through `TRACKING_CHECKPOINT_INTERVAL_SECONDS`; this is distinct from the writer's one-second flush ticker. Stream acquisition/reclaim and algorithm details remain in [tracking streams](tracking-streams.md) and [deviation](../specifications/tracking-deviation.md).

## Delivery and progress

Outbox claims one event with a 30-second fenced lease; work and acknowledgement have separate five-/two-second bounds. Retry backoff caps at 256 seconds without automatic maximum-attempt discard. See [outbox](../architecture/outbox.md) for exact queries, head-of-line ordering and retention. `dispatched_at` means server-side handoff, not client receipt.

Asset cleanup sweeps at most 100 rows under a 45-second context; storage failures reschedule after five minutes. Inspect `status`, `cleanup_after`, `claimed_at`, path presence and upload expiry. It waits for PUT expiry plus an hour and preserves ambiguous legacy rows. Poll sweeps up to 100 due rows under a 20-second context; failed OPEN rows remain retryable. `isExpired:true` with OPEN status indicates a pending closure, not permission to vote late.

Asset processing leases one row per sweep for three minutes, under a 90-second work context. It records a unique final key before copying and inspects that copy. Adoption is fenced by status/token/DB-time expiry. Missing ffprobe or temporary storage/disk errors retry after five minutes; invalid bytes become REJECTED. Audio/video probe work is bounded to 25 seconds. Install ffprobe locally (or set `FFPROBE_PATH`); Docker includes FFmpeg. Ensure writable temporary disk space. The cleanup worker also sweeps up to 100 orphan attempts and 100 staging copies; kept final attempts are excluded. See [Asset](../../module/asset/README.md) for exact states, limits and V18 legacy reinspection.

```sql
SELECT type, count(*) FROM outbox_events
WHERE dispatched_at IS NULL GROUP BY type;
SELECT status, count(*) FROM media_asset GROUP BY status;
SELECT id, ends_at FROM polls
WHERE status = 'open' AND ends_at <= CURRENT_TIMESTAMP;
```

Use a least-privilege inspection connection; these are read-only checks. Look for `outbox:`, `asset cleanup:` and Poll deadline failure logs. `/health` checks PostgreSQL and Redis reachability only. No existing endpoint proves that every worker is progressing, and there is no implemented per-worker health/metrics contract.

## Restart and shutdown

Pending database rows survive API restart. Outbox leases expire and can redeliver; clients deduplicate and resynchronize. Asset object deletion can repeat using the saved key. Poll finalization is locked/idempotent, so concurrent workers do not publish multiple closure events. Socket rooms and access gates remain process-local; restart requires reconnect and authorized HTTP refresh/replay.

The shutdown mechanism and deferred ordering are described in the
[wiring section](#starting-and-stopping-background-runners). These are best-effort
paths, not proof every external operation completed. Independent deletion intent
does not depend on a room staying alive.

## Seeding and migration maintenance

Seed commands require a previously migrated PostgreSQL schema; the seeder's AutoMigrate call is commented out. Run `go run . seeder --help` and entity-specific help to inspect flags. Location seeding reverse-geocodes pins through Goong, with `--limit` default 10, paired `--lat`/`--lng`, semicolon-separated `--coords` or positional coordinates. The root CLI repairs PowerShell-split decimal arguments. Verified places are persisted even if previously found only in cache.

`seeder user --default` uses `USER_NAME`, `USER_EMAIL`, `USER_PASSWORD` and logs in; its token output is sensitive. `seeder user --fake` or `--file` supplies accounts without overwriting existing usernames. `seeder trip` uses `USER_NAME` as owner, `--members` to select riders, and `--location-ids` to select ordered main-branch locations. Without those lists it uses bundled riders and up to ten earliest locations. It does not create a Group. See [command registration](../../cmd/cli/seed/command.go) and [Trip seed implementation](../../internal/seed/trip/SeedTrip.go).

Inside the app image use `/app/Road-To-Destination-BE seeder ...`; its Alpine shell is `sh`. New migration numbers must be chosen from the current registry, not copied from historical V1–V14 ranges. Pre-model backfills prepare existing columns/data; post-model work adds constraints that depend on newly registered tables. Test both an empty database and a repeated migration against disposable schemas before rollout.

## Infrastructure and limitations

`docker compose up --build` starts PostgreSQL 18, Redis 7, app and redirect worker with the configured health dependencies. Compose does not run schema migration automatically. For a new database, start infrastructure, run `go run . migrate` with matching connection settings, then start API and worker. In-container DB/Redis hostnames differ from host-process settings. `DB_URL`/`REDIS_URL` take precedence over separate fields in their configuration code; an inherited URL can therefore override expected host values.

Compose currently omits R2 variables from app environment; supply an explicit override for media testing. Do not assume `.env` substitution forwards every value to containers. R2 bucket CORS remains necessary for browser PUTs even when the local test proxy avoids REST CORS. Multiple API instances require socket owner routing beyond PostgreSQL outbox claiming.

## References

[Dispatcher](../../module/share/outbox/Dispatcher.go), [retention](../../module/share/outbox/Retention.go), [Asset worker](../../module/asset/worker/CleanupWorker.go), [Poll worker](../../module/poll/worker/DeadlineWorker.go), [checkpoint writer](../../module/tracking/worker/CheckpointWriter.go), [Compose](../../docker-compose.yml), [simulator](../../internal/test-realtime/README.md).
