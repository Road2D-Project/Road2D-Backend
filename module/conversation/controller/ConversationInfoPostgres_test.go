package controller_test

import (
	"strings"
	"testing"

	"Road-To-Destination-BE/module/conversation/model/response"
	"Road-To-Destination-BE/module/share/configuration"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
)

func TestConversationInfoIsSharedIndependentAndReplayable(t *testing.T) {
	f := chatDatabase(t)
	c := f.trip(t)
	path := "/conversations/" + c.ID.String()
	original := decode[response.ConversationResponse](t, f.get(t, &f.owner, path, 200))
	if original.Name != "Private chat in discoverable trip" || original.AvtURL != nil {
		t.Fatalf("initial info: %+v", original)
	}
	body := map[string]any{"name": "  Chuyến đi tuyệt vời  ", "avt_url": "https://example.test/chat.png"}
	updated := decode[response.ConversationResponse](t, f.send(t, &f.member, "PATCH", path, body, 200))
	if updated.Name != "Chuyến đi tuyệt vời" || updated.AvtURL == nil || *updated.AvtURL != body["avt_url"] || updated.SummaryVersion != 1 {
		t.Fatalf("updated info: %+v", updated)
	}
	noop := decode[response.ConversationResponse](t, f.send(t, &f.member, "PATCH", path, body, 200))
	if noop.SummaryVersion != updated.SummaryVersion {
		t.Fatal("unchanged patch emitted another event")
	}
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatal(err)
	}
	list := decode[response.ConversationListResponse](t, f.get(t, &f.owner, "/conversations", 200))
	if len(list.Conversations) != 1 || list.Conversations[0].Name != updated.Name || list.Conversations[0].AvtURL == nil || *list.Conversations[0].AvtURL != *updated.AvtURL {
		t.Fatalf("shared list info lost after migration: %+v", list)
	}
	var trip tripModel.Trip
	if err := f.db.First(&trip, "id=?", c.TripID).Error; err != nil || trip.Name != original.Name {
		t.Fatalf("chat rename changed Trip: %v %+v", err, trip)
	}
	events := decode[response.EventListResponse](t, f.get(t, &f.owner, path+"/events?afterEventSeq=0", 200))
	if len(events.Events) != 1 || events.Events[0].Type != "chat.conversationInfoUpdated" || strings.Contains(string(events.Events[0].Payload), "https://") {
		t.Fatalf("public info invalidation: %+v", events)
	}
	renamed := decode[response.ConversationResponse](t, f.send(t, &f.owner, "PATCH", path, map[string]any{"name": "Tên mới"}, 200))
	if renamed.AvtURL == nil || *renamed.AvtURL != *updated.AvtURL {
		t.Fatal("name-only patch cleared avatar")
	}
	cleared := decode[response.ConversationResponse](t, f.send(t, &f.owner, "PATCH", path, map[string]any{"avt_url": nil}, 200))
	if cleared.AvtURL != nil || cleared.Name != renamed.Name {
		t.Fatalf("avatar clearing changed name: %+v", cleared)
	}
}

func TestConversationInfoRejectsInvalidInputAndInactiveMembers(t *testing.T) {
	f := chatDatabase(t)
	c := f.trip(t)
	path := "/conversations/" + c.ID.String()
	for _, body := range []map[string]any{
		{}, {"name": nil}, {"name": " \n\t"}, {"name": "invalid\x00name"}, {"name": strings.Repeat("ạ", 256)},
		{"avt_url": 123}, {"avt_url": "javascript:alert(1)"}, {"avt_url": "https://user:pass@example.test/a"},
		{"avt_url": "/relative.png"}, {"unknown": "field"},
	} {
		f.send(t, &f.owner, "PATCH", path, body, 400)
	}
	body := map[string]any{"name": strings.Repeat("ạ", 255)}
	f.send(t, nil, "PATCH", path, body, 401)
	f.send(t, &f.outsider, "PATCH", path, body, 404)
	f.send(t, &f.member, "PATCH", path, body, 200)
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id=? AND user_id=?", c.TripID, f.member.ID).Update("status", enum.MembershipKicked).Error; err != nil {
		t.Fatal(err)
	}
	f.send(t, &f.member, "PATCH", path, body, 404)
	detail := decode[response.ConversationResponse](t, f.get(t, &f.owner, path, 200))
	if detail.Name != body["name"] || detail.SummaryVersion != 1 {
		t.Fatalf("failed mutations changed info: %+v", detail)
	}
}
