# Asset upload and confirmation

Both `POST /v1/assets/upload` and `POST /v1/assets/:assetsId/confirm` require
authentication. Uploader ownership comes from the authenticated user; a legacy
`uploaderId`, `referenceId` and `orderInStorage` request properties are ignored.
Only a content transaction can establish a parent relationship and display order.

Upload requests supply `contentType`, `assetName`, the exact `sizeBytes`, and
`access_support` (`comment`, `post`, or `message`). The response retains its
existing `AssetId` field and temporary PUT URL, path, required headers, and expiry.
PUT raw bytes of the exact declared size using those headers. Parse the JSON
response rather than copying JSON-escaped URLs literally.

The service creates the UUID and path, signs the URL, then persists the pending
record before returning that URL. It stores `object_path`, never the signed PUT
URL. Signing/insertion failure returns the original error without issuing a
misdirected storage delete. No client can use an upload URL that was not returned.

Confirm loads the caller's asset, HEADs its stored path, and verifies actual size
and MIME metadata against the declaration/policy before the conditional status
update. Missing or foreign IDs return 404; missing upload, metadata mismatch, or
unsupported state returns 409. Repeating an already-confirmed request is safe.
This is metadata confirmation, not inspection of image bytes/codecs/duration.

Run the existing migration command to add the object path, claim and cleanup columns.
Legacy rows containing only a PUT URL require a new upload; confirmation returns
409 instead of guessing their path. The old `url` column remains for compatibility
but is not written or exposed by the new flow. No application migration is run
automatically by these changes.

`GET /v1/assets/:assetsId` returns owner-only metadata while unbound. Pending
assets have no viewing URL; confirmed assets receive a fresh temporary GET URL
(one-hour TTL). Once claimed, every viewer, including the uploader, must pass
the injected `AttachmentReadAuthorizer`. The Social implementation resolves the
trusted `post_assets`/`comment_assets` relations and applies Post visibility plus
live Comment state where applicable. Deleting/deleted and
unauthorized assets return 404. IDs, upload prefixes and query parameters grant
no permission. Message integration is not wired yet.

`DELETE /v1/assets/:assetsId` returns 204 for an owned unreferenced asset or its
existing deleted tombstone. Missing/foreign IDs return 404. A claimed asset or
legacy nonnull reference returns 409: removal goes through its parent. Deletion first
locks the row and commits DELETING, then deletes the exact stored R2 object path,
then commits DELETED. Storage/database failures keep retry state and the key.
The caller retries DELETE after 503. GET and confirm cannot resurrect that state.
Database tombstones are retained; no object key is accepted from a request.

Post defines `PostAssets` and Comment defines `CommentAssets` as consumer interfaces.
Social's transaction-bound
adapter calls `access.ContentAssets`: claim checks authenticated ownership,
CONFIRMED state and absence of a previous claim under row locks. Post applies its
own image/video policy, then inserts ordered links in the same transaction.
`claimed_at` is permanent, so an asset cannot be moved/reused after detach.

Removing a Post/Comment attachment or deleting its parent atomically removes links and sets
DELETING/`cleanup_after`. These rows form a durable deletion queue independent of
the chat outbox. Post deletion also retires all its Comment/reply attachments.
The API's cleanup worker sweeps each minute, deleting exact keys
outside transactions; storage failures retry after five minutes. Unbound uploads
older than 24 hours are queued under the same locks as claim. Legacy reference
rows are preserved for manual reconciliation.

The worker waits past PUT expiry plus one hour for in-flight uploads. Direct
DELETE leaves a cleanup marker for a final sweep too. An existing PUT URL remains
valid until expiry and can recreate an object before that sweep. Very long
in-flight uploads need an R2 lifecycle backstop. Existing viewing URLs remain
bearer credentials until expiry/object deletion; changing parent access prevents
new URLs. Immutable final-object promotion and byte inspection remain separate
work; CONFIRMED means metadata checked.

Tests use fake storage and optional isolated PostgreSQL schemas via
`ROAD2D_TEST_POSTGRES_DSN`. No test uploads/deletes real R2 objects.
