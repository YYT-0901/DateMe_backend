package web

import (
	"embed"
	"encoding/json"
)

// Files contains the notification catalog and the downloadable Agent Skill.
//
//go:embed messages/*.json skill
var Files embed.FS

func Catalog() (map[string]string, error) {
	data, err := Files.ReadFile("messages/zh-CN.json")
	if err != nil {
		return nil, err
	}
	var text map[string]string
	err = json.Unmarshal(data, &text)
	return text, err
}
