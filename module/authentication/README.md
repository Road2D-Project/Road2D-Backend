# Authentication and user profiles

Accounts use a stable, unique `username` for authentication. Profile editing
changes display information without renaming the account or invalidating its
sessions. Avatar upload/confirmation/deletion continues through the existing
`/v1/auth/user/avatar` endpoints.

Authentication reads only `id`, `username`, and `session_version` into an
`AuthUser` identity. The request context contains no password hash, contact
details, or profile fields. Session-version and per-login revocation checks
still run. Profile endpoints load their own current read projection separately;
that query also excludes credentials and suppresses owner-only values for other
viewers before constructing the response.

## Profile API

All profile routes require Bearer authentication:

| Method | Path | Result |
|---|---|---|
| GET | `/v1/auth/user/me` | Own profile, including private contact and vehicle note fields |
| GET | `/v1/auth/user/:id` | User profile; private fields are included only for the owner |
| PATCH | `/v1/auth/user/me` | Update the authenticated account's profile; returns 204 |

Example PATCH body:

```json
{
  "displayName": "Nguyễn Tấn Đạt",
  "bio": "Một người thích ngắm biển",
  "vehicleName": "Wave tàu",
  "vehicleNote": "63AD-11699"
}
```

At least one field is required. Fields are optional individually; omitted values
stay unchanged. A string is trimmed before validation and storage; `null`, an
empty string, or whitespace clears that field. Limits count Unicode characters:
100 for `displayName`, 500 for `bio`, 100 for `vehicleName`, and 200 for
`vehicleNote`. Non-string/non-null values, NUL characters, unknown properties,
multiple JSON documents, and bodies larger than 32 KiB are rejected. Invalid
input never partially updates the profile. The endpoint accepts no target user
ID and cannot edit username, email, phone, avatar, password, or session version.
PATCH fields use the shared `share.Optional[string]` type to distinguish
omission, null and a typed string without retaining raw JSON in the service.

After 204, refetch `GET /v1/auth/user/me`. Profile saves do not require R2 signing;
GET responses resolve a fresh avatar URL when an avatar is set. Both GET routes
return `id`, `createdTime`, `updatedTime`, `username`, `displayName`, `bio`,
`vehicleName`, and optional `avatarUrl`. Empty/unset display names fall back to
the username. `email`, `numberPhone`, and `vehicleNote` are owner-only and are
omitted from another viewer's response; an empty owner's vehicle note is `""`.
All profile responses use `Cache-Control: private, no-store`.
Both GET routes also include `followerCount`, `followingCount`, and
`viewerIsFollowing`. Counts are the target account's incoming/outgoing follow
edges; `viewerIsFollowing` describes the authenticated viewer following that
account and is false when viewing one's own profile. These values are read from
current follow data in the same SQL statement as the profile.

These fields are stored on `users`. The existing `go run . migrate` command adds
the new columns with empty-string defaults and length constraints through
AutoMigrate; run it before deploying the updated API. Existing accounts keep
their credentials and use username as the display-name fallback. Repeated
migration preserves edited profile values. No profile data is backfilled from
the frontend's previous device-only storage: the frontend must PATCH saved
values to sync them.

Validation and owner/public projection are covered by service tests and
PostgreSQL HTTP tests. Set `ROAD2D_TEST_POSTGRES_DSN` to a disposable test server
and run `go test ./module/authentication/... ./module/share/configuration/...`.
Integration tests create their own schemas. See [Swagger](../../docs/swagger.json)
for the generated request and response schemas.

## User images

Profiles expose freshly signed `avatarUrl` and `coverUrl`. Cover mutations use
`POST /auth/user/cover`, `POST /auth/user/cover/confirm`, and `DELETE /auth/user/cover`.
See [user image responses and cover workflow](../../docs/specifications/user-images.md)
for the contract, avatar-bearing lists, URL expiry and V20 migration.
