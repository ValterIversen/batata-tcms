package view

import "testing"

func TestTextOnKeepsButtonsReadable(t *testing.T) {
	for color, want := range map[string]string{
		"#2563eb": "#ffffff", "#7c3aed": "#ffffff", "#000000": "#ffffff",
		"#fe7f00": "#0f172a", "#facc15": "#0f172a", "#ffffff": "#0f172a",
	} {
		if got := textOn(color); got != want {
			t.Errorf("textOn(%s) = %s, esperado %s", color, got, want)
		}
	}
}
