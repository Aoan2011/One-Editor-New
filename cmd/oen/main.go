// Command oen is the one-editor-new terminal editor.
package main

import (
	"fmt"
	"os"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/term"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const version = "0.1.0-dev"

func main() {
	scr, err := term.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
	defer scr.Close()

	if err := run(scr); err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
}

func run(scr *term.Screen) error {
	draw := func() {
		w, h := scr.Size()
		c := ui.NewCanvas(w, h)
		st := tcell.StyleDefault.Foreground(tcell.GetColor("#cdd6f4")).Background(tcell.GetColor("#1e1e2e"))
		accent := st.Foreground(tcell.GetColor("#89b4fa")).Bold(true)
		muted := st.Foreground(tcell.GetColor("#6c7086"))
		c.Fill(0, 0, w, h, st)
		title := "one-editor-new"
		c.Put((w-ui.Width(title))/2, h/2-1, ui.Width(title), title, accent)
		sub := "lightweight terminal editor · press q to quit"
		c.Put((w-ui.Width(sub))/2, h/2+1, ui.Width(sub), sub, muted)
		c.Flush(scr)
		scr.Show()
	}
	draw()
	for ev := range scr.Events() {
		switch e := ev.(type) {
		case *tcell.EventResize:
			scr.Sync()
			draw()
		case *tcell.EventKey:
			if e.Key() == tcell.KeyCtrlC || e.Str() == "q" || e.Key() == tcell.KeyEscape {
				return nil
			}
		}
	}
	return nil
}
