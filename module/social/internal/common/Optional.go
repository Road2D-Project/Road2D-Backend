package common

import "Road-To-Destination-BE/module/share"

// Optional distinguishes an omitted PATCH field from an explicit null or value.
type Optional[T any] = share.Optional[T]
