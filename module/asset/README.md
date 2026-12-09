# Asset upload and confirmation

Both `POST /v1/assets/upload` and `POST /v1/assets/:assetsId/confirm` require
authentication. Uploader ownership comes from the authenticated user; a legacy
`uploaderId` request property is ignored. Reference IDs/order are metadata only,
not evidence of access to a post, comment, or conversation.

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

Run the existing migration command to add the nullable `object_path` column.
Legacy rows containing only a PUT URL require a new upload; confirmation returns
409 instead of guessing their path. The old `url` column remains for compatibility
but is not written or exposed by the new flow. No application migration is run
automatically by these changes.

`GET /v1/assets/:assetsId` returns owner-only metadata. Pending assets have no
viewing URL; confirmed assets receive a fresh temporary GET URL (the storage
adapter currently uses a one-hour viewing TTL). Deleting/deleted and foreign
assets return 404. Knowing an ID is not a read permission. Other viewers must
later be authorized through the owning post/comment/message integration.

`DELETE /v1/assets/:assetsId` returns 204 for an owned unreferenced asset or its
existing deleted tombstone. Missing/foreign IDs return 404. A nonnull reference
returns 409: removal must go through the owning content workflow. Deletion first
locks the row and commits DELETING, then deletes the exact stored R2 object path,
then commits DELETED. Storage/database failures keep retry state and the key.
The caller retries DELETE after 503. GET and confirm cannot resurrect that state.
Database tombstones are retained; no object key is accepted from a request.

Attachment authorization/claiming, abandoned-upload/background deletion cleanup,
and immutable final-object promotion remain separate lifecycle work. An existing
PUT URL remains valid until expiry and can recreate a deleted object; current
DELETE removes the object at that moment but does not revoke the upload URL.
Existing viewing URLs also remain bearer credentials until expiry/object deletion.
Confirmed must not be treated as inspected immutable media by consumers yet.

Tests use fake storage and optional isolated PostgreSQL schemas via
`ROAD2D_TEST_POSTGRES_DSN`. No test uploads/deletes real R2 objects.
