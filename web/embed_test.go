package web

import (
	"bytes"
	"strings"
	"testing"
	"text/template"
)

func TestCatalogsParityAndTemplates(t *testing.T) {
	catalogs, err := Catalogs()
	if err != nil {
		t.Fatalf("load catalogs: %v", err)
	}
	for _, lang := range []string{"zh-CN", "en"} {
		catalog, ok := catalogs[lang]
		if !ok || len(catalog) == 0 {
			t.Fatalf("missing catalog for %s", lang)
		}
		for key, value := range catalog {
			if strings.TrimSpace(value) == "" {
				t.Fatalf("empty message %s.%s", lang, key)
			}
			tmpl, err := template.New(key).Option("missingkey=error").Parse(value)
			if err != nil {
				t.Fatalf("invalid template %s.%s: %v", lang, key, err)
			}
			var buf bytes.Buffer
			sample := map[string]any{
				"Code":     "123456",
				"Name":     "Alice",
				"Actor":    "Alice",
				"Title":    "Coffee",
				"Start":    "2030-06-03 09:30",
				"End":      "2030-06-03 10:30",
				"Timezone": "Asia/Shanghai",
				"URL":      "http://127.0.0.1:8080/#bookings",
				"Event":    "Alice submitted a booking request",
			}
			if err := tmpl.Execute(&buf, sample); err != nil {
				t.Fatalf("execute template %s.%s: %v", lang, key, err)
			}
		}
	}
	if catalogs["zh-CN"]["busy"] == catalogs["en"]["busy"] {
		t.Fatal("en catalog busy text was not translated")
	}
}

func TestAssistantKnowledgeForLanguage(t *testing.T) {
	zh := AssistantKnowledgeFor("zh-CN")
	en := AssistantKnowledgeFor("en")
	if !strings.Contains(zh, "DateMe 系统知识") {
		t.Fatal("missing Chinese assistant knowledge")
	}
	if !strings.Contains(en, "DateMe System Knowledge") {
		t.Fatal("missing English assistant knowledge")
	}
	if AssistantKnowledgeFor("unknown") != zh {
		t.Fatal("unknown language should fall back to Chinese knowledge")
	}
}
