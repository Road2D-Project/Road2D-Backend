package model

import (
	"regexp"
	"strings"
)

// MessageLinkPattern is shared by PostgreSQL selection and Go extraction so
// messages are filtered before LIMIT using the same definition of a link.
const MessageLinkPattern = `(^|[^A-Za-z0-9_@])((https?://|www\.)[A-Za-z0-9][^[:space:]<>"']*)`

var messageLinks = regexp.MustCompile("(?i)" + MessageLinkPattern)

func ExtractMessageLinks(text string) []string {
	links := []string{}
	seen := map[string]bool{}
	for _, match := range messageLinks.FindAllStringSubmatch(text, -1) {
		link := strings.TrimRight(match[2], ".,;:!?")
		// Retain balanced brackets in URLs, while removing surrounding prose.
		for len(link) > 0 {
			last := link[len(link)-1]
			opening := byte(0)
			switch last {
			case ')':
				opening = '('
			case ']':
				opening = '['
			case '}':
				opening = '{'
			}
			if opening == 0 || strings.Count(link, string(last)) <= strings.Count(link, string(opening)) {
				break
			}
			link = strings.TrimRight(link[:len(link)-1], ".,;:!?")
		}
		if strings.HasPrefix(strings.ToLower(link), "www.") {
			link = "https://" + link
		}
		if !seen[link] {
			links = append(links, link)
			seen[link] = true
		}
	}
	return links
}
