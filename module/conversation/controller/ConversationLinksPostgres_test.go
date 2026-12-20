package controller_test

import (
	"net/url"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/conversation/model/response"
	"github.com/google/uuid"
)

func TestConversationLinksHTTPListsPagesAndEnforcesAccess(t *testing.T) {
	f := chatDatabase(t)
	c := f.trip(t)
	base := "/conversations/" + c.ID.String()
	first := decode[response.MessageResponse](t, f.send(t, &f.owner, "POST", base+"/messages", map[string]any{"clientMessageId": uuid.NewString(), "text": "https://example.com/old"}, 201))
	decode[response.MessageResponse](t, f.send(t, &f.member, "POST", base+"/messages", map[string]any{"clientMessageId": uuid.NewString(), "text": "Plain text"}, 201))
	newest := decode[response.MessageResponse](t, f.send(t, &f.member, "POST", base+"/messages", map[string]any{"clientMessageId": uuid.NewString(), "text": "www.example.test/new https://example.com/other"}, 201))
	path := base + "/links"
	w := f.get(t, &f.owner, path+"?limit=1", 200)
	page := decode[response.ConversationLinksListResponse](t, w)
	if len(page.Links) != 1 || page.Links[0].MessageID != newest.ID || len(page.Links[0].URLs) != 2 || !page.HasMore || page.NextCursor == "" || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("first HTTP page: %+v", page)
	}
	if strings.Contains(w.Body.String(), "requestHash") || strings.Contains(w.Body.String(), "assetIds") {
		t.Fatal("link response leaked internal or media fields")
	}
	older := decode[response.ConversationLinksListResponse](t, f.get(t, &f.owner, path+"?limit=1&cursor="+url.QueryEscape(page.NextCursor), 200))
	if len(older.Links) != 1 || older.Links[0].MessageID != first.ID || older.HasMore || older.NextCursor != "" {
		t.Fatalf("older HTTP page: %+v", older)
	}
	for _, query := range []string{"limit=0", "limit=", "limit=-1", "limit=101", "limit=bad", "limit=1&limit=2", "cursor=bad", "cursor=e30", "cursor=x&cursor=y"} {
		f.get(t, &f.owner, path+"?"+query, 400)
	}
	f.get(t, nil, path, 401)
	f.get(t, &f.outsider, path, 404)
	f.get(t, &f.owner, "/conversations/"+uuid.NewString()+"/links", 404)
	f.get(t, &f.owner, "/conversations/invalid/links", 400)
	f.get(t, &f.member, path+"?cursor="+url.QueryEscape(page.NextCursor), 400)
	f.get(t, &f.owner, "/conversations/"+uuid.NewString()+"/links?cursor="+url.QueryEscape(page.NextCursor), 400)
	f.send(t, &f.owner, "DELETE", base+"/messages/"+first.ID.String(), nil, 204)
	f.send(t, &f.member, "PATCH", base+"/messages/"+newest.ID.String(), map[string]any{"expectedRevision": newest.Revision, "text": "Removed links"}, 200)
	empty := decode[response.ConversationLinksListResponse](t, f.get(t, &f.owner, path, 200))
	if empty.Links == nil || len(empty.Links) != 0 || empty.HasMore {
		t.Fatalf("deleted/edited links remained visible: %+v", empty)
	}
}
