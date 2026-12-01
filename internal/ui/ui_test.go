package ui

import (
	"html/template"
	"strings"
	"testing"
)

func TestBaseCSSRendersUnescapedInStyle(t *testing.T) {
	tmpl := template.Must(template.New("").Funcs(Funcs()).Parse(`<style>{{baseCSS}}</style>`))
	var out strings.Builder
	if err := tmpl.Execute(&out, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `font-family: var(--mono)`) || strings.Contains(out.String(), "ZgotmplZ") {
		t.Errorf("stylesheet was not emitted verbatim: %.200s", out.String())
	}
}

func TestInitial(t *testing.T) {
	initial := Funcs()["initial"].(func(string) string)
	for in, want := range map[string]string{"alice": "a", "Émile": "É", "": "�"} {
		if got := initial(in); got != want {
			t.Errorf("initial(%q) = %q, want %q", in, got, want)
		}
	}
}
