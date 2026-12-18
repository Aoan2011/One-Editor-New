package theme

import (
	"os"
	"path/filepath"
	"testing"

	textmate "github.com/eugenioenko/textmate-go"
)

func TestDefaultThemeIsCatppuccinMocha(t *testing.T) {
	th := Default()
	if th.P.Base != "#1e1e2e" || th.P.Text != "#cdd6f4" {
		t.Fatalf("palette = %+v", th.P)
	}
	if fg, bg := th.ModeInsert.GetForeground(), th.ModeInsert.GetBackground(); int64(fg.Hex()) != 0x11111b || int64(bg.Hex()) != 0xa6e3a1 {
		t.Fatalf("mode insert colors = %v on %v", fg, bg)
	}
	if s := th.Syntax[textmate.TokenCategoryKeyword]; s == th.Default {
		t.Error("keyword category should differ from plain text")
	}
	if len(th.Logo) < 5 {
		t.Errorf("logo gradient has %d rows, want at least 5", len(th.Logo))
	}
}

func TestLoadUserThemeOverridesPalette(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0755); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"ocean","palette":{"base":"#001122","blue":"#123456","bogus":"#ffffff"}}`
	if err := os.WriteFile(filepath.Join(dir, "themes", "ocean.json"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	th := Load("ocean")
	if th.Name != "ocean" || th.P.Base != "#001122" || th.P.Blue != "#123456" {
		t.Fatalf("loaded = %+v", th.P)
	}
	if th.P.Green != "#a6e3a1" {
		t.Errorf("untouched palette entry changed: %q", th.P.Green)
	}
	if names := List(); len(names) == 0 || names[len(names)-1] != "ocean" {
		t.Errorf("List() = %v, want ocean included", names)
	}
}

func TestLoadUnknownThemeFallsBackToDefault(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	th := Load("does-not-exist")
	if th.Name != "lazyvim" || th.P.Base != "#1e1e2e" {
		t.Fatalf("fallback theme = %q %q", th.Name, th.P.Base)
	}
}
