package web

import (
	"embed"
	"encoding/json"
	"fmt"
)

// Files contains the notification catalogs and the downloadable Agent Skill.
//
//go:embed messages/*.json skill assistant.md assistant.en.md
var Files embed.FS

//go:embed assistant.md
var AssistantKnowledge string

//go:embed assistant.en.md
var AssistantKnowledgeEN string

func AssistantKnowledgeFor(lang string) string {
	if lang == "en" {
		return AssistantKnowledgeEN
	}
	return AssistantKnowledge
}

func Catalog() (map[string]string, error) {
	return loadCatalog("messages/zh-CN.json")
}

func Catalogs() (map[string]map[string]string, error) {
	zh, err := loadCatalog("messages/zh-CN.json")
	if err != nil {
		return nil, err
	}
	en, err := loadCatalog("messages/en.json")
	if err != nil {
		return nil, err
	}
	for key := range zh {
		if _, ok := en[key]; !ok {
			return nil, fmt.Errorf("missing en catalog key: %s", key)
		}
	}
	for key := range en {
		if _, ok := zh[key]; !ok {
			return nil, fmt.Errorf("unexpected en catalog key: %s", key)
		}
	}
	return map[string]map[string]string{
		"zh-CN": zh,
		"en":    en,
	}, nil
}

func loadCatalog(path string) (map[string]string, error) {
	data, err := Files.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var text map[string]string
	err = json.Unmarshal(data, &text)
	return text, err
}
