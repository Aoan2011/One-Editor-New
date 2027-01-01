package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// previewGraphicSpec describes one image block to place using a terminal
// graphics protocol after the text frame has been flushed.
type previewGraphicSpec struct {
	Src      string // local image path
	RawSrc   string // original Markdown destination
	Alt      string
	Protocol string // "kitty" or "iterm2"
	Cols     int
	Rows     int
	X, Y     int // screen cell coordinates of the block's top-left
	MaxCols  int
}

// GraphicsProtocolFromEnv detects the terminal graphics protocol supported by
// the current terminal environment. It returns "kitty", "iterm2" or "" when
// no supported inline graphics protocol is known (the preview then renders a
// text placeholder).
func GraphicsProtocolFromEnv(getenv func(string) string) string {
	if getenv == nil {
		return ""
	}
	if getenv("KITTY_WINDOW_ID") != "" {
		return "kitty"
	}
	termName := strings.ToLower(getenv("TERM"))
	termProg := strings.ToLower(getenv("TERM_PROGRAM"))
	if strings.Contains(termName, "kitty") || termProg == "ghostty" {
		return "kitty"
	}
	switch termProg {
	case "wezterm", "iterm.app":
		return "iterm2"
	}
	if strings.Contains(termName, "wezterm") || strings.Contains(termName, "iterm") {
		return "iterm2"
	}
	return ""
}

func (a *App) graphicsProtocol() string {
	if a.mdGraphicsProbe != nil {
		return a.mdGraphicsProbe()
	}
	return GraphicsProtocolFromEnv(os.Getenv)
}

// previewImageGraphicPlan resolves src relative to the active Markdown file
// and decides whether it can be displayed with a supported graphics protocol.
// It returns the protocol, cell columns/rows and resolved local path; an empty
// protocol means the caller should render the text fallback.
func (a *App) previewImageGraphicPlan(src string, wrapCol int) (proto string, cols, rows int, localPath string) {
	proto = a.graphicsProtocol()
	if proto == "" || src == "" {
		return "", 0, 0, ""
	}
	low := strings.ToLower(src)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "data:") {
		return "", 0, 0, ""
	}
	path := src
	if strings.HasPrefix(low, "file://") {
		if u, err := url.Parse(src); err == nil {
			path = u.Path
		} else {
			path = strings.TrimPrefix(src, "file://")
		}
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		t := a.ActiveTab()
		base := a.root
		if t != nil && t.Buf != nil && t.Buf.Doc != nil && t.Buf.Doc.Path != "" {
			base = filepath.Dir(t.Buf.Doc.Path)
		}
		if base != "" {
			path = filepath.Join(base, path)
		}
	}
	path = filepath.Clean(path)
	f, err := os.Open(path)
	if err != nil {
		return "", 0, 0, ""
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", 0, 0, ""
	}
	cols = min(wrapCol, 40)
	if cols < 4 {
		cols = max(4, wrapCol)
	}
	// Assume roughly twice as tall as wide terminal cells.
	rows = int(float64(cols)*float64(cfg.Height)/float64(cfg.Width)*0.5 + 0.5)
	if rows < 2 {
		rows = 2
	}
	if rows > 20 {
		rows = 20
	}
	return proto, cols, rows, path
}

// resetPreviewGraphics clears the per-frame graphics queue.
func (a *App) resetPreviewGraphics() {
	a.previewGraphics = a.previewGraphics[:0]
}

// flushPreviewGraphics writes inline image sequences after the text frame is
// shown. When the image blocks or their screen positions did not change the
// emission is skipped to avoid re-uploading the payload every frame. Failures
// and terminals without a Tty are ignored (the text placeholder stays visible).
func (a *App) flushPreviewGraphics() {
	if a.scr == nil {
		return
	}
	if len(a.previewGraphics) == 0 {
		if a.previewGraphicsShown {
			if a.previewGraphicsProto == "kitty" {
				_, _ = a.scr.WriteRaw([]byte("\x1b_Ga=d,d=A\x1b\\"))
			}
			a.previewGraphicsShown = false
			a.previewGraphicsSig = ""
			a.previewGraphicsProto = ""
		}
		return
	}
	var sig strings.Builder
	for _, g := range a.previewGraphics {
		st, _ := os.Stat(g.Src)
		mod := int64(0)
		if st != nil {
			mod = st.ModTime().UnixNano() ^ st.Size()
		}
		fmt.Fprintf(&sig, "%s|%s|%d|%d,%d|%d|%d|%d;", g.Protocol, g.Src, mod, g.X, g.Y, g.Cols, g.Rows, g.MaxCols)
	}
	if sig.String() == a.previewGraphicsSig && a.previewGraphicsShown {
		return
	}
	// Switching away from kitty images: clear existing kitty placements.
	if a.previewGraphicsShown && a.previewGraphicsProto == "kitty" {
		_, _ = a.scr.WriteRaw([]byte("\x1b_Ga=d,d=A\x1b\\"))
	}
	for _, g := range a.previewGraphics {
		seq, err := buildPreviewGraphicSequence(g)
		if err != nil {
			continue
		}
		if _, err := a.scr.WriteRaw(seq); err != nil {
			return
		}
		a.previewGraphicsShown = true
		a.previewGraphicsSig = sig.String()
		a.previewGraphicsProto = g.Protocol
	}
}

// buildPreviewGraphicSequence encodes one image block as terminal escape
// sequences (moves the cursor to the block and uploads/displays the image).
func buildPreviewGraphicSequence(g previewGraphicSpec) ([]byte, error) {
	f, err := os.Open(g.Src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	// Re-encode as PNG so the kitty protocol can always use f=100.
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	payload := base64.StdEncoding.EncodeToString(buf.Bytes())
	cols, rows := max(1, g.Cols), max(1, g.Rows)
	var out bytes.Buffer
	fmt.Fprintf(&out, "\x1b[%d;%dH", g.Y+1, g.X+1)
	switch g.Protocol {
	case "kitty":
		const chunkSize = 4096
		for off := 0; off < len(payload); off += chunkSize {
			end := min(len(payload), off+chunkSize)
			more := 0
			if end < len(payload) {
				more = 1
			}
			if off == 0 {
				fmt.Fprintf(&out, "\x1b_Ga=T,f=100,t=d,q=2,C=1,c=%d,r=%d,m=%d;", cols, rows, more)
			} else {
				fmt.Fprintf(&out, "\x1b_Gm=%d;", more)
			}
			out.WriteString(payload[off:end])
			out.WriteString("\x1b\\")
		}
	case "iterm2":
		fmt.Fprintf(&out, "\x1b]1337;File=inline=1;width=%d;height=%d;preserveAspectRatio=1:%s\x07", cols, rows, payload)
	default:
		return nil, fmt.Errorf("unsupported graphics protocol %q", g.Protocol)
	}
	// Park the cursor back at the block origin; the terminal cursor is hidden
	// in preview mode anyway.
	fmt.Fprintf(&out, "\x1b[%d;%dH", g.Y+1, g.X+1)
	return out.Bytes(), nil
}
