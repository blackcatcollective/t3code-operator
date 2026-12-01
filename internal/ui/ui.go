// Package ui holds the stylesheet and template helpers shared by the operator web admin and the per-environment
// admin sidecar so the two stay visually consistent.
package ui

import (
	_ "embed"
	"html/template"
	"unicode/utf8"
)

//go:embed base.css
var baseCSS string

func Funcs() template.FuncMap {
	return template.FuncMap{
		// #nosec G203 -- the stylesheet is a compile-time embedded asset, not user input.
		"baseCSS": func() template.CSS { return template.CSS(baseCSS) },
		"initial": func(s string) string {
			r, _ := utf8.DecodeRuneInString(s)
			return string(r)
		},
	}
}
