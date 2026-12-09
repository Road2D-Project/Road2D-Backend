# Object storage

## Overview

The adapter signs requests and performs object metadata/deletion operations against a private R2 bucket using the S3 API. It does not own persistent Asset rows or parent-content permissions.

## Terminology

Namespace is a logical key prefix. Object path is a permanent logical key within that prefix. A signed URL is an expiring bearer capability, not a database identity. `MediaAsset.ObjectPath` belongs to Asset; avatar/cover paths belong to Authentication/Trip.

## Design

`Client` validates key construction, applies per-file policy, signs PUT/GET, performs HEAD and deletes exact paths. `MediaService` and `ImageService` support feature-specific ownership/confirmation. Asset supplies its own persistent lifecycle. Bucket setup, signed headers, CORS and avatar/cover workflow remain canonical in [R2 media](../../docs/operations/r2-media.md).

## Workflows

A caller reserves a path and requests a signed PUT; the browser uploads raw bytes with the returned headers. The owning service validates metadata through HEAD and stores a permanent path. Authorized readers request fresh GET URLs. Confirmation does not inspect file bytes or revoke an existing PUT URL.

## API Reference

This package exposes Go capabilities rather than HTTP routes: `SignUpload`, `ValidateSignedUpload`, `HeadObject`, `DownloadURL`, `Delete`. Feature controllers own HTTP authorization and request DTOs.

## Integration

Authentication and Trip use image-only workflows. Asset uses shared media policy and supplies Post/Comment lifecycle through Social's adapter. There is no current copy-to-final-key/inspection pipeline.

## Consistency and Reliability

Object operations are not atomic with PostgreSQL. Content transactions persist deletion intent; the Asset worker handles external deletion afterward. PUT URLs last 15 minutes; GET URLs last one hour. Changing parent permissions only blocks subsequent signing.

## Configuration

See [R2 setup](../../docs/operations/r2-media.md) and [environment template](../../.env.example). Default decimal limits are 5,000,000 bytes/image, 25,000,000/video and 5,000,000/audio. These are per-file limits, not total account quotas.

## Limitations

MIME is metadata, not codec/byte verification. Presigned PUTs remain reusable until expiry. Accepted audio types in this adapter do not imply Message attachment support.

## References

[Client](Client.go), [media service](MediaService.go), [Asset lifecycle](../asset/README.md).
