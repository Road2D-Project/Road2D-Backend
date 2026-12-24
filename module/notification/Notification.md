# Personal notifications

Run `go run . migrate` before starting the updated server. AutoMigrate creates
`notifications` and the nullable `trip_members.invitor_id`; step V24 adds the inbox
pagination index. Existing invitations keep working, but replies cannot notify
their original inviter when its ID was never stored.

## HTTP (Bearer authentication)

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v1/notifications?limit=20&cursor=...&unreadOnly=true&category=community&type=user.followed` | Newest first, maximum 100 per page |
| GET | `/v1/notifications/unread-count` | `{ "unreadCount": 3 }` |
| PATCH | `/v1/notifications/:notificationId/read` | Idempotently read one owned notification |
| POST | `/v1/notifications/read-all` | Read currently committed unread notifications |

Write endpoints require no body. `unreadOnly` defaults to false. An empty inbox
returns `items: []`. A cursor belongs to the current user and unread filter; reuse
`nextCursor` unchanged with the same category, type and unread filter. Other users' notification IDs return 404 when marking read.
Unknown or duplicate list query parameters return 400.

`category` is optional: `community` covers follows, reactions, comments/replies,
ratings and accepted friendships; `invitations` covers friendship requests and
trip admission/invitation events. `explore` is reserved for future discovery
events. `type` optionally narrows to one exact event type. Both filters apply
before the cursor and limit. `unreadCounts` always reports the recipient's total
unread count for each category; the existing `unreadCount` remains the overall total.

List response:

```json
{
  "items": [{
    "id": "<notification UUID>",
    "type": "trip.joinRequested",
    "title": "Yêu cầu tham gia chuyến đi",
    "body": "An muốn tham gia chuyến Đà Lạt.",
    "actor": { "id": "<user UUID>", "username": "an", "displayName": "An" },
    "data": { "tripId": "<trip UUID>", "tripName": "Đà Lạt", "userId": "<applicant UUID>" },
    "createdAt": "2026-12-24T08:00:00Z",
    "readAt": null
  }],
  "hasMore": false,
  "unreadCount": 1
}
```

`actor.avatarUrl` is an optional signed URL resolved when responding; storage keys
and private profile fields are excluded. Deleted actors become `actor: null`.
`data.tripName` is a historical snapshot; use the current trip API to fetch current
state. Open trip details using `data.tripId`, otherwise open `data.userId`'s profile.
Notification text is currently Vietnamese; `type` and structured data let clients
render localized text. Reading a notification never approves a join request.

## Events on the existing `/v1/realtime/me` WebSocket

```json
{
  "type": "notification.created",
  "payload": {
    "eventId": "<outbox UUID>",
    "notification": { "id": "<notification UUID>", "type": "user.followed", "readAt": null }
  }
}
```

The `notification` object has the full shape of a list item.

```json
{
  "type": "notification.readUpdated",
  "payload": {
    "eventId": "<outbox UUID>",
    "read": { "notificationId": "<notification UUID>", "all": false, "readAt": "2026-12-24T08:05:00Z" }
  }
}
```

For read-all, `read` contains `all: true` and `readAt`, without `notificationId`.
Treat it as an inbox invalidation and refetch. Refresh the unread count after either
event. Fetch the list and badge on every WS connection/reconnection; no WS replay
or push notification is provided. Do not send notification write commands over WS.

Outbox delivery only publishes to an existing personal room. Offline delivery
completes without creating a room, while the notification remains in the inbox.
Queue errors retry. Delivery is at least once: deduplicate by `eventId` and upsert
by notification ID. A delayed creation event loads the current read state; never
replace a non-null local `readAt` with null. Events do not carry a badge count or
promise global ordering. Only the recipient can read or mark their inbox.

## Domain notification types

| Type | Recipient |
| --- | --- |
| `user.followed` | Followed user; repeating an existing follow creates nothing |
| `post.reacted` | Post author, only on initial like |
| `post.commented` | Post author, only on initial comment creation |
| `post.replied` | Post author and parent comment author, deduplicated and subject to current post access |
| `post.rated` | Trip-post author, only on the first rating by this user |
| `friend.requested` | Addressee of a new/reopened request |
| `friend.accepted` | Original requester, including acceptance through a cross-request |
| `trip.joinRequested` | Current active leader/admin |
| `trip.joinAccepted`, `trip.joinRejected` | Applicant |
| `trip.invitationSuggested` | Current active leader/admin, excluding the suggesting actor |
| `trip.invitationSuggestionRejected` | Original proposer, when its ID is known |
| `trip.invitationCreated` | Invitee, including staff-approved suggestions |
| `trip.invitationAccepted`, `trip.invitationDeclined` | Original inviter, when its ID is known |

Self-notifications are skipped. A member's suggestion does not notify the invitee
until staff approve it. Existing create/fork behavior that directly adds active
friends is unchanged and is not an invitation event. There are no notifications
for unfollow, removing reactions, updating ratings or groups in this increment.
Social event data contains post/comment IDs, not post or comment text. The post
API rechecks access when opening the target; the notification itself is history.

All producers append notifications and outbox rows inside the domain transaction.
Failed notification/outbox persistence rolls back the triggering mutation.
Join/invitation actions still call the existing trip APIs, which revalidate current
permissions, capacity, trip status and pending state. Notifications are history,
not proof that an old request is still actionable.
