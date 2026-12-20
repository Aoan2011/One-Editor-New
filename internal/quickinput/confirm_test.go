package quickinput

import "testing"

func TestNewConfirmDefaults(t *testing.T) {
	c := NewConfirm("Delete file", "Delete foo.go?")
	if c.Title != "Delete file" || c.Message != "Delete foo.go?" {
		t.Fatalf("title/message = %q/%q", c.Title, c.Message)
	}
	if len(c.Options) != 2 || c.Options[0] != "OK" || c.Options[1] != "Cancel" {
		t.Fatalf("Options = %v, want [OK Cancel]", c.Options)
	}
	if c.Sel != 0 {
		t.Fatalf("Sel = %d, want 0", c.Sel)
	}
	if c.Danger {
		t.Fatal("Danger = true, want false")
	}
	sel, ok := c.Selected()
	if !ok || sel != "OK" {
		t.Fatalf("Selected = %q, %v; want OK, true", sel, ok)
	}
}

func TestNewConfirmCustomOptions(t *testing.T) {
	opts := []string{"Allow", "Deny"}
	c := NewConfirm("Run command?", "Allow this command?", opts...)
	if len(c.Options) != 2 || c.Options[0] != "Allow" || c.Options[1] != "Deny" {
		t.Fatalf("Options = %v, want [Allow Deny]", c.Options)
	}
	if c.Sel != 0 {
		t.Fatalf("Sel = %d, want 0", c.Sel)
	}
	// Mutating the caller's slice must not affect the confirm.
	opts[0] = "CHANGED"
	if c.Options[0] != "Allow" {
		t.Fatalf("Options aliases caller slice: %v", c.Options)
	}

	single := NewConfirm("Notice", "Done", "Close")
	if len(single.Options) != 1 || single.Options[0] != "Close" {
		t.Fatalf("single option = %v", single.Options)
	}
	if _, ok := single.Selected(); !ok {
		t.Fatal("Selected with one option returned false")
	}
}

func TestConfirmMoveClamps(t *testing.T) {
	c := NewConfirm("t", "m") // OK, Cancel
	if c.Sel != 0 {
		t.Fatalf("Sel = %d, want 0", c.Sel)
	}
	c.Move(-1)
	if c.Sel != 0 {
		t.Fatalf("Sel = %d, want 0 (clamped)", c.Sel)
	}
	c.Move(1)
	if c.Sel != 1 {
		t.Fatalf("Sel = %d, want 1", c.Sel)
	}
	c.Move(5)
	if c.Sel != 1 {
		t.Fatalf("Sel = %d, want 1 (clamped, no wrap)", c.Sel)
	}
	c.Move(-5)
	if c.Sel != 0 {
		t.Fatalf("Sel = %d, want 0 (clamped, no wrap)", c.Sel)
	}

	three := NewConfirm("t", "m", "A", "B", "C")
	three.Move(2)
	if three.Sel != 2 {
		t.Fatalf("Sel = %d, want 2", three.Sel)
	}
	three.Move(-1)
	if three.Sel != 1 {
		t.Fatalf("Sel = %d, want 1", three.Sel)
	}
	three.Sel = 99
	three.Move(0)
	if three.Sel != 2 {
		t.Fatalf("Sel = %d, want clamped to 2", three.Sel)
	}
	three.Sel = -4
	three.Move(0)
	if three.Sel != 0 {
		t.Fatalf("Sel = %d, want clamped to 0", three.Sel)
	}
}

func TestConfirmSelected(t *testing.T) {
	c := NewConfirm("t", "m", "Allow", "Deny")
	got, ok := c.Selected()
	if !ok || got != "Allow" {
		t.Fatalf("Selected = %q, %v; want Allow, true", got, ok)
	}
	c.Move(1)
	got, ok = c.Selected()
	if !ok || got != "Deny" {
		t.Fatalf("Selected = %q, %v; want Deny, true", got, ok)
	}
	c.Sel = -1
	if got, ok := c.Selected(); ok || got != "" {
		t.Fatalf("Selected(-1) = %q, %v; want empty, false", got, ok)
	}
	c.Sel = 2
	if got, ok := c.Selected(); ok || got != "" {
		t.Fatalf("Selected(len) = %q, %v; want empty, false", got, ok)
	}

	// Zero value with no options.
	var zero Confirm
	if got, ok := zero.Selected(); ok || got != "" {
		t.Fatalf("zero Selected = %q, %v; want empty, false", got, ok)
	}
}

func TestConfirmChoose(t *testing.T) {
	c := NewConfirm("Run?", "Allow this command?", "Allow", "Deny")
	if i, ok := c.Choose("allow"); !ok || i != 0 {
		t.Fatalf("Choose(allow) = %d, %v; want 0, true", i, ok)
	}
	if i, ok := c.Choose("DENY"); !ok || i != 1 {
		t.Fatalf("Choose(DENY) = %d, %v; want 1, true", i, ok)
	}
	if i, ok := c.Choose("Deny"); !ok || i != 1 {
		t.Fatalf("Choose(Deny) = %d, %v; want 1, true", i, ok)
	}
	if i, ok := c.Choose("y"); ok || i != 0 {
		t.Fatalf("Choose(y) = %d, %v; want 0, false", i, ok)
	}
	if i, ok := c.Choose(""); ok || i != 0 {
		t.Fatalf("Choose(empty) = %d, %v; want 0, false", i, ok)
	}
	// Choose is a pure lookup: it must not move Sel.
	c.Move(1)
	if i, ok := c.Choose("Allow"); !ok || i != 0 {
		t.Fatalf("Choose(Allow) = %d, %v; want 0, true", i, ok)
	}
	if c.Sel != 1 {
		t.Fatalf("Choose changed Sel to %d, want 1", c.Sel)
	}

	// First match wins when labels collide.
	dup := NewConfirm("t", "m", "Yes", "yes", "No")
	if i, ok := dup.Choose("YES"); !ok || i != 0 {
		t.Fatalf("Choose on duplicates = %d, %v; want 0, true", i, ok)
	}

	var zero Confirm
	if i, ok := zero.Choose("OK"); ok || i != 0 {
		t.Fatalf("zero Choose = %d, %v; want 0, false", i, ok)
	}
}

func TestConfirmOptionAt(t *testing.T) {
	c := NewConfirm("t", "m", "Allow", "Deny", "Always")
	cases := []struct {
		row  int
		want string
		ok   bool
	}{
		{0, "Allow", true},
		{1, "Deny", true},
		{2, "Always", true},
		{-1, "", false},
		{3, "", false},
		{100, "", false},
	}
	for _, tc := range cases {
		got, ok := c.OptionAt(tc.row)
		if got != tc.want || ok != tc.ok {
			t.Errorf("OptionAt(%d) = %q, %v; want %q, %v", tc.row, got, ok, tc.want, tc.ok)
		}
	}

	var zero Confirm
	if got, ok := zero.OptionAt(0); ok || got != "" {
		t.Fatalf("zero OptionAt(0) = %q, %v; want empty, false", got, ok)
	}
}

func TestConfirmZeroValueMove(t *testing.T) {
	var zero Confirm
	zero.Move(1)
	if zero.Sel != 0 {
		t.Fatalf("zero Move Sel = %d, want 0", zero.Sel)
	}
	zero.Sel = 5
	zero.Move(-1)
	if zero.Sel != 0 {
		t.Fatalf("zero Move(-1) Sel = %d, want 0", zero.Sel)
	}
}
