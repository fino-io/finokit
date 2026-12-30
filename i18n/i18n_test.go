package i18n

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func testCatalogs() fstest.MapFS {
	return fstest.MapFS{
		"locales/zh-CN.yaml": {Data: []byte(`
greeting: "你好，{name}"
only_default: "默认文案"
`)},
		"locales/en-US.yaml": {Data: []byte(`
greeting: "Hello, {name}"
only_default: "Default text"
`)},
	}
}

func TestNewAndLocales(t *testing.T) {
	bundle, err := New("zh_CN", testCatalogs(), "locales/*.yaml")
	require.NoError(t, err)
	require.Equal(t, "zh-CN", bundle.DefaultLocale())
	require.Equal(t, []string{"zh-CN", "en-US"}, bundle.Locales())
}

func TestNewErrors(t *testing.T) {
	_, err := New("zh-CN", nil, "locales/*.yaml")
	require.Error(t, err)

	_, err = New("fr-FR", testCatalogs(), "locales/*.yaml")
	require.Error(t, err)

	_, err = New("zh-CN", testCatalogs(), "missing/*.yaml")
	require.Error(t, err)
}

func TestMatch(t *testing.T) {
	bundle, err := New("zh-CN", testCatalogs(), "locales/*.yaml")
	require.NoError(t, err)

	tests := []struct {
		name   string
		raw    string
		want   string
		wantOK bool
	}{
		{name: "exact", raw: "en-US", want: "en-US", wantOK: true},
		{name: "underscore", raw: "zh_CN", want: "zh-CN", wantOK: true},
		{name: "region fallback", raw: "en-GB", want: "en-US", wantOK: true},
		{name: "accept language q-value", raw: "fr-FR,en;q=0.9,zh-CN;q=0.5", want: "en-US", wantOK: true},
		{name: "unsupported", raw: "ja-JP", want: "", wantOK: false},
		{name: "empty", raw: "   ", want: "", wantOK: false},
		{name: "invalid", raw: "!!!", want: "", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := bundle.Match(tt.raw)
			require.Equal(t, tt.wantOK, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestRender(t *testing.T) {
	files := fstest.MapFS{
		"locales/zh-CN.yaml": {Data: []byte(`
greeting: "你好，{name}"
only_default: "默认文案"
two: "{a} -> {b}"
`)},
		"locales/en-US.yaml": {Data: []byte(`
greeting: "Hello, {name}"
`)},
	}
	bundle, err := New("zh-CN", files, "locales/*.yaml")
	require.NoError(t, err)

	require.Equal(t, "Hello, Alice", bundle.Render("en-US", "greeting", Params{"name": "Alice"}))
	require.Equal(t, "Hello, Bob", bundle.Render("fr-FR,en;q=0.8", "greeting", Params{"name": "Bob"}))
	require.Equal(t, "默认文案", bundle.Render("en-US", "only_default"))
	require.Equal(t, "missing.key", bundle.Render("en-US", "missing.key"))
	// Param value containing placeholder syntax must not be re-interpolated.
	require.Equal(t, "{b} -> val", bundle.Render("zh-CN", "two", Params{"a": "{b}", "b": "val"}))
	// Multiple Params maps merge left-to-right.
	require.Equal(t, "1 -> 2", bundle.Render("zh-CN", "two", Params{"a": 1}, Params{"b": 2}))
}

func TestValidate(t *testing.T) {
	valid, err := New("zh-CN", testCatalogs(), "locales/*.yaml")
	require.NoError(t, err)
	require.NoError(t, valid.Validate())

	invalidFiles := fstest.MapFS{
		"locales/zh-CN.yaml": {Data: []byte(`
missing: "缺失"
mismatch: "你好 {name}"
`)},
		"locales/en-US.yaml": {Data: []byte(`
mismatch: "Hello {user}"
extra: "Extra"
`)},
	}
	invalid, err := New("zh-CN", invalidFiles, "locales/*.yaml")
	require.NoError(t, err)

	err = invalid.Validate()
	require.Error(t, err)
	require.ErrorContains(t, err, `missing key "missing"`)
	require.ErrorContains(t, err, `key "mismatch" placeholders [user] do not match "zh-CN" [name]`)
	require.ErrorContains(t, err, `extra key "extra"`)
}
