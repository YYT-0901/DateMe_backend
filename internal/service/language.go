package service

import "context"

const (
	DefaultLanguage = "zh-CN"
	EnglishLanguage = "en"
)

type languageContextKey struct{}

func NormalizeLanguage(value string) (string, bool) {
	switch value {
	case DefaultLanguage:
		return DefaultLanguage, true
	case EnglishLanguage:
		return EnglishLanguage, true
	default:
		return "", false
	}
}

func WithLanguage(ctx context.Context, value string) context.Context {
	lang, ok := NormalizeLanguage(value)
	if !ok {
		lang = DefaultLanguage
	}
	return context.WithValue(ctx, languageContextKey{}, lang)
}

func LanguageFromContext(ctx context.Context) string {
	if ctx != nil {
		if lang, ok := ctx.Value(languageContextKey{}).(string); ok {
			if normalized, valid := NormalizeLanguage(lang); valid {
				return normalized
			}
		}
	}
	return DefaultLanguage
}

func (s *Service) SetCatalogs(catalogs map[string]map[string]string) {
	s.Catalogs = make(map[string]map[string]string, len(catalogs))
	for lang, entries := range catalogs {
		copyMap := make(map[string]string, len(entries))
		for k, v := range entries {
			copyMap[k] = v
		}
		s.Catalogs[lang] = copyMap
	}
	if entries, ok := s.Catalogs[DefaultLanguage]; ok {
		s.Text = entries
	}
}

func (s *Service) textFor(lang, key string) string {
	if catalog, ok := s.Catalogs[lang]; ok {
		if value, ok := catalog[key]; ok {
			return value
		}
	}
	if value, ok := s.Text[key]; ok {
		return value
	}
	if catalog, ok := s.Catalogs[DefaultLanguage]; ok {
		if value, ok := catalog[key]; ok {
			return value
		}
	}
	return ""
}

func (s *Service) hasText(lang, key string) (string, bool) {
	if catalog, ok := s.Catalogs[lang]; ok {
		if value, ok := catalog[key]; ok {
			return value, true
		}
	}
	if value, ok := s.Text[key]; ok {
		return value, true
	}
	if catalog, ok := s.Catalogs[DefaultLanguage]; ok {
		if value, ok := catalog[key]; ok {
			return value, true
		}
	}
	return "", false
}
