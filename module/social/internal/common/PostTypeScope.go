package common

import "Road-To-Destination-BE/utils/enum"

// PostTypeScope preserves unfiltered cursors and binds filtered cursors to their type.
func PostTypeScope(scope string, postType *enum.PostType) string {
	if postType == nil {
		return scope
	}
	return scope + "/type/" + postType.String()
}
