package cmd

import "testing"

func TestResolveStartViewSpecs(t *testing.T) {
	for _, s := range []string{"specs", " Specs "} {
		view, err := resolveStartView(s)
		if err != nil {
			t.Fatalf("resolveStartView(%q): %v", s, err)
		}
		if view.String() != "Specs" {
			t.Errorf("resolveStartView(%q) = %s, want Specs", s, view)
		}
	}
}
