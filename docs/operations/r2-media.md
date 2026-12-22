# Private media on Cloudflare R2

All objects use the single bucket in `R2_BUCKET_NAME`. Keep public access disabled:
neither a custom domain nor `R2_PUBLIC_BASE_URL` is required. The API signs uploads
for 15 minutes and viewing URLs for five minutes for Assets, one hour for avatar/Trip. Refetch the owning resource to refresh
an expired viewing URL. Anyone holding a viewing URL can read that object until
the link expires or the object is deleted.

## Configuration

Set `R2_ACCOUNT_ID`, `R2_BUCKET_NAME`, `R2_ACCESS_KEY_ID`, and
`R2_SECRET_ACCESS_KEY`. The existing names `R2_ACCESS_TOKEN` and
`R2_SECRET_ACCESS_TOKEN` also work as fallbacks. These must contain the R2 S3
Access Key ID and Secret Access Key, not a general Cloudflare bearer token.
The credentials need object read/write access to this bucket.

The default S3 endpoint is `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` with
region `auto`. Set `R2_ENDPOINT` for a jurisdiction-specific S3 endpoint.

Size limits are decimal bytes and can be overridden through the environment:

```dotenv
MEDIA_MAX_IMAGE_BYTES=50000000
MEDIA_MAX_VIDEO_BYTES=25000000
MEDIA_MAX_AUDIO_BYTES=5000000
```

Invalid or nonpositive configured limits fail validation rather than disabling it.
Images allow PNG, JPEG, and WebP. HEIC/HEIF and ProRAW/DNG must be converted by the client before upload. The reusable media service also allows MP4/WebM
video and MP3, M4A, AAC, Ogg, WebM, and WAV audio. Avatars and trip covers continue
to accept images only.

## Browser CORS

In the R2 bucket settings, configure CORS for your actual frontend origins. For
example, replace the origin in this policy before applying it:

```json
[
  {
    "AllowedOrigins": ["http://localhost:3000"],
    "AllowedMethods": ["PUT", "GET", "HEAD"],
    "AllowedHeaders": ["Content-Type", "Cache-Control", "Range"],
    "ExposeHeaders": ["ETag", "Content-Length", "Content-Range", "Accept-Ranges"],
    "MaxAgeSeconds": 3600
  }
]
```

Do not add application JWTs, Supabase API keys, or R2 credentials to requests sent
to the signed storage URL. Your usual application authentication is still needed
when requesting or confirming uploads through this backend.

## Avatar and trip-cover upload

1. Request `POST /v1/auth/user/avatar?contentType=image/png&sizeBytes=12345`,
   or `POST /v1/trips/<tripID>/image?contentType=image/png&sizeBytes=12345`.
   Use the exact file size. A missing, zero, or invalid size returns 400; a size
   above the configured limit returns 413.
2. The response contains `url`, `path`, `method`, `headers`, and `expiresAt`.
   PUT the raw file bytes to `url` using the supplied headers and exact file size.
   Do not use `FormData`. The URL signs the content type and content length.
3. Confirm with `POST /v1/auth/user/avatar/confirm`, or
   `POST /v1/trips/<tripID>/image/confirm`, and JSON `{"path":"<returned path>"}`.
4. The backend checks ownership, actual stored size, and Content-Type metadata.
   Invalid files are deleted and their keys are not saved. A successful response
   contains a temporary viewing `url`.

Example direct upload after obtaining `signed` from the backend:

```js
const headers = { ...signed.headers };
// Browsers supply this forbidden request header themselves from the file body.
for (const name of Object.keys(headers)) {
  if (name.toLowerCase() === "content-length") delete headers[name];
}
const uploaded = await fetch(signed.url, {
  method: signed.method,
  headers,
  body: file,
});
if (!uploaded.ok) throw new Error("Upload failed");
// Now confirm signed.path through the authenticated backend endpoint.
```

The actual R2 key is `<namespace>/<ownerID>/<uploadUUID>.<extension>`, with separate
`avatar` and `trip` prefixes. Each replacement uses a new key. The previous object
is deleted only after the new key is saved successfully.

Profiles and trip responses generate fresh viewing URLs. Graph responses are not
cached as serialized JSON because they contain signed URLs. Database columns
`users.avatar_url` and `trips.image_url` are retained but now store permanent keys;
their Go model fields are `AvatarPath` and `ImagePath`. Internal paths never appear
in profile/trip JSON. No schema or existing-image migration is performed.

## Shared Asset integration

The adapter supports configured image/video/audio MIME policies. Reservations, inspection, final-key promotion and Post/Comment/Message lifecycle belong to [Asset](../../module/asset/README.md); [Social](../../module/social/README.md) and [Conversation](../../module/conversation/README.md) supply parent visibility and order. An accepted storage MIME does not imply every content endpoint accepts that type.

Asset uploads use `asset/staging/`; inspection copies to a unique `asset/final/` key and only READY is served. Confirm returns 202 while processing; poll GET by asset ID. Local audio/video needs ffprobe in PATH or `FFPROBE_PATH`; Docker installs FFmpeg. Storage credentials need GetObject, CopyObject and DeleteObject as well as upload permissions. Keep a lifecycle backstop scoped to staging; do not expire all final objects. Apply V18 before starting workers; legacy CONFIRMED rows are re-inspected and temporarily omit media.

Avatar/cover workflows retain their existing path-based metadata confirmation; this Asset pipeline does not change them. No transcoding or instant revocation of issued URLs is provided.

## References

[Adapter boundary](../../module/objectStorage/README.md), [R2 Go SDK](https://developers.cloudflare.com/r2/examples/aws/aws-sdk-go/), [presigned URLs](https://developers.cloudflare.com/r2/api/s3/presigned-urls/), [CORS](https://developers.cloudflare.com/r2/buckets/cors/).

## Profile covers and user summaries

Profile covers use the same image upload/confirm workflow under
`/v1/auth/user/cover`, with the separate `profile-cover` namespace and
`users.cover_url` key column (V20). User summaries sign avatars on each authorized
HTTP response; signed URLs are not stored in the database. See
[the user images contract](../specifications/user-images.md) for response fields.
