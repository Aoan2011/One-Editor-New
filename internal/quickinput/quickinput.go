// Package quickinput provides terminal-independent state models for the
// editor's transient overlays: a fuzzy-filtered list (quick open, command
// palette, live grep), a single-line text input and a modal confirmation.
//
// The package imports neither tcell nor any UI package; hosts render the
// exported state and translate key events into the model methods.
package quickinput

// defaultListLimit caps a filtered list when List.Limit is not positive.
// It matches the 200-row cap used by the app-local palette.
const defaultListLimit = 200
