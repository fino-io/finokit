package i18n

import (
	"errors"
	"fmt"
	"slices"
	"sort"
)

// Validate checks that every loaded locale defines the exact same key set
// and {param} placeholder set as the default locale.
func (b *Bundle) Validate() error {
	if b == nil {
		return fmt.Errorf("i18n: bundle must not be nil")
	}

	base := b.messages[b.defaultLocale]
	baseKeys := sortedKeys(base)

	var errs []error
	for _, locale := range b.locales {
		if locale == b.defaultLocale {
			continue
		}

		catalog := b.messages[locale]
		for _, key := range baseKeys {
			msg, ok := catalog[key]
			if !ok {
				errs = append(errs, fmt.Errorf("i18n: locale %q missing key %q", locale, key))
				continue
			}

			want := extractPlaceholders(base[key])
			got := extractPlaceholders(msg)
			if !slices.Equal(want, got) {
				errs = append(errs, fmt.Errorf("i18n: locale %q key %q placeholders %v do not match %q %v", locale, key, got, b.defaultLocale, want))
			}
		}

		for _, key := range sortedKeys(catalog) {
			if _, ok := base[key]; !ok {
				errs = append(errs, fmt.Errorf("i18n: locale %q has extra key %q not in %q", locale, key, b.defaultLocale))
			}
		}
	}

	return errors.Join(errs...)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func extractPlaceholders(msg string) []string {
	matches := placeholderPattern.FindAllStringSubmatch(msg, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		name := m[1]
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}

	sort.Strings(out)
	return out
}
