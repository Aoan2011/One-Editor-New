//go:build linux

package clipboard

// Wayland tools are tried before X11 tools so native Wayland sessions do not
// need XWayland. Missing or failing candidates fall through to the next one.
var (
	linuxReadCandidates = []cmdSpec{
		{name: "wl-paste", args: []string{"--no-newline"}},
		{name: "xclip", args: []string{"-selection", "clipboard", "-o"}},
		{name: "xsel", args: []string{"--clipboard", "--output"}},
	}
	linuxWriteCandidates = []cmdSpec{
		{name: "wl-copy"},
		{name: "xclip", args: []string{"-selection", "clipboard", "-in"}},
		{name: "xsel", args: []string{"--clipboard", "--input"}},
	}
)

func platformReadText() (string, error) {
	return runFirstText(linuxReadCandidates, "")
}

func platformWriteText(text string) error {
	return runFirstWrite(linuxWriteCandidates, text)
}
