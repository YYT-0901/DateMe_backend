package web

import (
	"embed"
	"encoding/json"
)

// Files keeps the UI and its copy available in the standalone binary.
//
//go:embed templates/*.html static/*.css static/*.js messages/*.json messages/*.js skill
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
