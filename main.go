package main

import (
	_ "time/tzdata"

	"Road-To-Destination-BE/cmd"
)

//go:generate go run github.com/swaggo/swag/cmd/swag@v1.8.12 init -g cmd/server/main.go -d . --exclude ./docs,.agents,.cursor,.git,tmp_chat_work,tmp_chat_build_cache,tmp_chat_postgres,tmp_social_postgres,tmp_chat_links_postgres,tmp_commit_split,tmp_conversation_links_swagger,tmp_media_diagnosis,tmp_profile_commits,tmp_publish_commits,tmp_trip_verification -o ./docs --parseInternal --outputTypes go,json,yaml

func main() {
	cmd.Execute()
}
