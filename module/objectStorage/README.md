# Object storage

## Overview

The adapter signs requests and performs object metadata/deletion operations against a private R2 bucket using the S3 API. It does not own persistent Asset rows or parent-content permissions.

## Terminology

Namespace is a logical key prefix. Object path is a permanent logical key within that prefix. A signed URL is an expiring bearer capability, not a database identity. `MediaAsset.ObjectPath` belongs to Asset; avatar/cover paths belong to Authentication/Trip.

## Design

`Client` validates keys, applies per-file policy, signs PUT/GET, performs HEAD, copies/downloads objects for server-side inspection and deletes exact paths. `MediaService` and `ImageService` support feature-specific ownership/confirmation. Asset supplies its persistent lifecycle. Bucket setup, headers, CORS and avatar/cover workflow remain canonical in [R2 media](../../docs/operations/r2-media.md).

## Workflows

A caller reserves a path and requests a signed PUT; the browser uploads raw bytes with the returned headers. The owning service validates metadata through HEAD and stores a permanent path. Authorized readers request fresh GET URLs. Confirmation does not inspect file bytes or revoke an existing PUT URL.

## API Reference

This package exposes Go capabilities rather than HTTP routes: `SignUpload`, `ValidateSignedUpload`, `HeadObject`, `CopyObject`, `OpenObject`, `DownloadURL`, `Delete`. Feature controllers own HTTP authorization and DTOs. Copy/Open use server credentials; clients never receive a PUT URL for the final key.

## Integration

Authentication and Trip retain image-only metadata confirmation. Asset uses shared media policy for Post/Comment/Message and owns the staging-to-final inspection pipeline. This low-level package does not itself inspect bytes or decide READY state.

## Consistency and Reliability

Object operations are not atomic with PostgreSQL. Content transactions persist deletion intent; Asset workers handle external work afterward. PUT URLs last 15 minutes. GET URLs last five minutes in the `asset` namespace and one hour for avatar/Trip. Changing parent permissions only blocks subsequent signing.

## Configuration

See [R2 setup](../../docs/operations/r2-media.md) and [environment template](../../.env.example). Default decimal limits are 50,000,000 bytes/image, 25,000,000/video and 5,000,000/audio. These are per-file limits, not total account quotas.

## Limitations

MIME here is metadata, not byte verification. Presigned staging PUTs remain reusable until expiry; Asset inspects a separate final copy before publishing. Avatar/Trip workflows retain their current metadata-only checks.

## References

[Client](Client.go), [media service](MediaService.go), [Asset lifecycle](../asset/README.md).
