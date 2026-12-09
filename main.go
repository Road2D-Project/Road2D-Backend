package main

import (
	_ "time/tzdata"

	"Road-To-Destination-BE/cmd"
)

//go:generate go run github.com/swaggo/swag/cmd/swag@v1.8.12 init -g cmd/server/main.go -d . --exclude ./docs,.agents,.cursor,.git,tmp_chat_work,tmp_chat_build_cache,tmp_chat_postgres,tmp_social_postgres -o ./docs --parseInternal --outputTypes go,json,yaml

func main() {
	cmd.Execute()
}
