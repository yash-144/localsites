package localsites

import (
	"path/filepath"
	"testing"
)

func TestAppearance(t *testing.T) {
	t.Setenv("LOCAL_SITES_DATA", filepath.Join(t.TempDir(), "new"))
	if look := Appearance(); look != "system" {
		t.Fatalf("starts as %q", look)
	}
	for _, look := range []string{"dark", "light", "system"} {
		if err := SetAppearance(look); err != nil || Appearance() != look {
			t.Fatalf("%s: got %q, %v", look, Appearance(), err)
		}
	}
	_ = SetAppearance("dark")
	if SetAppearance("purple") == nil || Appearance() != "dark" {
		t.Fatal("accepted a look that doesn't exist")
	}
	if err := Forget(); err != nil || Appearance() != "system" {
		t.Fatalf("uninstall left it behind: %v", err)
	}
}
