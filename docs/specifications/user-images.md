# User images in API responses

User summaries in post/comment authors (including feed and bookmarks), Trip and
Group members/invitations/join requests, and friend lists/search/requests expose
optional `avatarUrl`. Follow lists already expose the same field. A missing image
omits the field; clients should render their normal placeholder.

Conversation messages, media and links expose optional `senderAvatarUrl`.
Visible last-message previews include `senderId` and `senderAvatarUrl`.
Conversation `avatarUrl` mirrors the existing conversation image `avt_url`;
the legacy field is retained. A conversation image is separate from a user's avatar.

The HTTP response layer loads avatar paths in one batch for the authorized
response, signs each distinct user once, and never serializes permanent keys.
These are one-hour private viewing URLs; refetch the owning endpoint to refresh
them. Responses use `Cache-Control: private, no-store`. A signing/lookup failure
returns 503 instead of leaking a path or returning a partial list. Durable events
and database rows do not store signed user-image URLs.

## Profile cover

`GET /v1/auth/user/me` and `GET /v1/auth/user/{id}` expose optional `coverUrl`
alongside `avatarUrl`. Both images are visible on an authenticated public profile;
email, phone and vehicle notes remain owner-only.

1. `POST /v1/auth/user/cover?contentType=image/jpeg&sizeBytes=12345` returns
   `url`, `path`, `method`, `headers`, and `expiresAt`.
2. PUT the exact raw image bytes to `url` using the returned headers. Do not use
   FormData or attach the application's JWT to this storage request.
3. `POST /v1/auth/user/cover/confirm` with `{"path":"<returned path>"}` saves
   the cover key and returns `{"url":"<signed viewing URL>"}`.
4. `DELETE /v1/auth/user/cover` removes the cover and returns 204. Avatar is unchanged.

All three mutations require the profile owner's authentication. The cover uses
the `profile-cover/<userId>/<uploadId>.<ext>` storage namespace and a separate
nullable `users.cover_url` key column. PNG, JPEG and WebP are supported, with
the configured `MEDIA_MAX_IMAGE_BYTES` limit (default 50,000,000 bytes).
The workflow validates object metadata like avatars; it does not use Asset's
asynchronous PROCESSING/READY lifecycle or perform image transcoding.

Run the normal migration command before deploying this version. V20 adds the
cover column idempotently and preserves existing avatars and profile data.
