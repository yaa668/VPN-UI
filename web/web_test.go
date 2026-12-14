package web

import (
	"html/template"
	"testing"
)

func TestEmbeddedHTMLTemplatesAreLoaded(t *testing.T) {
	funcMap := template.FuncMap{
		"i18n": func(string, ...string) (string, error) { return "", nil },
	}
	tmpl, err := NewServer().getHtmlTemplate(funcMap)
	if err != nil {
		t.Fatalf("getHtmlTemplate() error = %v", err)
	}
	for _, name := range []string{
		"login.html",
		"index.html",
		"inbounds.html",
		"setting.html",
		"vpn.html",
	} {
		if tmpl.Lookup(name) == nil {
			t.Errorf("embedded template %q was not loaded", name)
		}
	}
}
