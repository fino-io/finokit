package i18n

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

var placeholderPattern = regexp.MustCompile(`\{([a-zA-Z0-9_.-]+)\}`)

// Params holds template placeholder values for message rendering.
type Params map[string]any

// Bundle holds embedded locale message catalogs and a BCP 47 matcher.
type Bundle struct {
	defaultLocale string
	locales       []string
	tags          []language.Tag
	matcher       language.Matcher
	messages      map[string]map[string]string
}

// New loads YAML locale catalogs matching pattern from files.
// Each matched filename (without extension) must be a valid BCP 47 language tag,
// and the catalog for defaultLocale must be present.
func New(defaultLocale string, files fs.FS, pattern string) (*Bundle, error) {
	if files == nil {
		return nil, fmt.Errorf("i18n: files must not be nil")
	}

	defTag, err := parseTag(defaultLocale)
	if err != nil {
		return nil, fmt.Errorf("i18n: invalid default locale %q: %w", defaultLocale, err)
	}
	canonicalDefault := defTag.String()

	matches, err := fs.Glob(files, pattern)
	if err != nil {
		return nil, fmt.Errorf("i18n: glob %q: %w", pattern, err)
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("i18n: no locale files matched %q", pattern)
	}
	sort.Strings(matches)

	messages := make(map[string]map[string]string, len(matches))
	parsedTags := make(map[string]language.Tag, len(matches))
	for _, match := range matches {
		data, err := fs.ReadFile(files, match)
		if err != nil {
			return nil, fmt.Errorf("i18n: read %s: %w", match, err)
		}

		rawLocale := strings.TrimSuffix(path.Base(match), path.Ext(match))
		tag, err := parseTag(rawLocale)
		if err != nil {
			return nil, fmt.Errorf("i18n: invalid locale file %s: %w", match, err)
		}
		locale := tag.String()
		if _, exists := messages[locale]; exists {
			return nil, fmt.Errorf("i18n: duplicate locale %q from %s", locale, match)
		}

		var catalog map[string]string
		if err := yaml.Unmarshal(data, &catalog); err != nil {
			return nil, fmt.Errorf("i18n: decode %s: %w", match, err)
		}
		if catalog == nil {
			catalog = map[string]string{}
		}
		messages[locale] = catalog
		parsedTags[locale] = tag
	}

	if _, ok := messages[canonicalDefault]; !ok {
		return nil, fmt.Errorf("i18n: default locale %q not found in %q", canonicalDefault, pattern)
	}

	locales := make([]string, 0, len(messages))
	locales = append(locales, canonicalDefault)
	for locale := range messages {
		if locale != canonicalDefault {
			locales = append(locales, locale)
		}
	}
	sort.Strings(locales[1:])

	tags := make([]language.Tag, len(locales))
	for i, locale := range locales {
		tags[i] = parsedTags[locale]
	}

	return &Bundle{
		defaultLocale: canonicalDefault,
		locales:       locales,
		tags:          tags,
		matcher:       language.NewMatcher(tags),
		messages:      messages,
	}, nil
}

// DefaultLocale returns the canonical default locale tag.
func (b *Bundle) DefaultLocale() string {
	if b == nil {
		return ""
	}
	return b.defaultLocale
}

// Locales returns a copy of the loaded canonical locale tags.
// The default locale is always first.
func (b *Bundle) Locales() []string {
	if b == nil {
		return nil
	}
	out := make([]string, len(b.locales))
	copy(out, b.locales)
	return out
}

// Match resolves a raw locale or Accept-Language header value to a loaded canonical locale.
// It returns ("", false) when raw is empty, invalid, or has no match.
func (b *Bundle) Match(raw string) (string, bool) {
	if b == nil {
		return "", false
	}
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "_", "-"))
	if raw == "" {
		return "", false
	}

	tags, _, err := language.ParseAcceptLanguage(raw)
	if err != nil || len(tags) == 0 {
		return "", false
	}

	_, index, confidence := b.matcher.Match(tags...)
	if confidence == language.No || index < 0 || index >= len(b.locales) {
		return "", false
	}
	return b.locales[index], true
}

// Render formats key for locale with optional {param} substitutions.
// Missing keys fall back to defaultLocale, then to key itself.
func (b *Bundle) Render(locale, key string, params ...Params) string {
	if b == nil {
		return key
	}

	msg, ok := b.lookup(locale, key)
	if !ok {
		return key
	}
	if len(params) == 0 {
		return msg
	}
	merged := mergeParams(params)
	if len(merged) == 0 {
		return msg
	}
	return interpolate(msg, merged)
}

func mergeParams(sets []Params) Params {
	if len(sets) == 1 {
		return sets[0]
	}
	var merged Params
	for _, set := range sets {
		for k, v := range set {
			if merged == nil {
				merged = make(Params, len(set))
			}
			merged[k] = v
		}
	}
	return merged
}

func (b *Bundle) lookup(locale, key string) (string, bool) {
	if catalog, ok := b.messages[locale]; ok {
		if msg, ok := catalog[key]; ok {
			return msg, true
		}
	}
	if matched, ok := b.Match(locale); ok && matched != locale {
		if msg, ok := b.messages[matched][key]; ok {
			return msg, true
		}
	}
	if msg, ok := b.messages[b.defaultLocale][key]; ok {
		return msg, true
	}
	return "", false
}

func interpolate(tmpl string, params Params) string {
	return placeholderPattern.ReplaceAllStringFunc(tmpl, func(token string) string {
		name := token[1 : len(token)-1]
		val, ok := params[name]
		if !ok {
			return token
		}
		return fmt.Sprint(val)
	})
}

func parseTag(raw string) (language.Tag, error) {
	normalized := strings.TrimSpace(strings.ReplaceAll(raw, "_", "-"))
	if normalized == "" {
		return language.Und, fmt.Errorf("empty locale tag")
	}
	tag, err := language.Parse(normalized)
	if err != nil {
		return language.Und, err
	}
	if tag == language.Und {
		return language.Und, fmt.Errorf("undefined locale tag")
	}
	return tag, nil
}
