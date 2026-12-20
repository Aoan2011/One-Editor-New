package clipboard

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"testing"
)

type fakeCall struct {
	name  string
	args  []string
	stdin string
}

// fakeCommands replaces runCmd and lookPath for the duration of the test.
// Only names listed in available are reported as found on PATH.
func fakeCommands(t *testing.T, available []string, runner cmdRunner) {
	t.Helper()
	oldRun, oldLook := runCmd, lookPath
	t.Cleanup(func() {
		runCmd = oldRun
		lookPath = oldLook
	})
	lookPath = func(file string) (string, error) {
		for _, name := range available {
			if name == file {
				return "/fake/bin/" + name, nil
			}
		}
		return "", exec.ErrNotFound
	}
	runCmd = runner
}

func recordingRunner(calls *[]fakeCall, fail map[string]bool, output map[string]string) cmdRunner {
	return func(name string, args []string, stdin string) (string, error) {
		*calls = append(*calls, fakeCall{
			name:  name,
			args:  append([]string(nil), args...),
			stdin: stdin,
		})
		if fail[name] {
			return "", errors.New("command failed: " + name)
		}
		return output[name], nil
	}
}

func TestRunFirstTextFallbackOrder(t *testing.T) {
	cands := []cmdSpec{
		{name: "wl-paste", args: []string{"--no-newline"}},
		{name: "xclip", args: []string{"-selection", "clipboard", "-o"}},
		{name: "xsel", args: []string{"--clipboard", "--output"}},
	}
	var calls []fakeCall
	// wl-paste is not installed, xclip runs but fails, xsel succeeds.
	fakeCommands(t, []string{"xclip", "xsel"}, recordingRunner(
		&calls,
		map[string]bool{"xclip": true},
		map[string]string{"xsel": "from-xsel"},
	))

	got, err := runFirstText(cands, "")
	if err != nil {
		t.Fatalf("runFirstText() error = %v, want nil", err)
	}
	if got != "from-xsel" {
		t.Fatalf("runFirstText() = %q, want %q", got, "from-xsel")
	}

	want := []fakeCall{
		{name: "xclip", args: []string{"-selection", "clipboard", "-o"}},
		{name: "xsel", args: []string{"--clipboard", "--output"}},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestRunFirstTextStopsAtFirstSuccess(t *testing.T) {
	cands := []cmdSpec{
		{name: "first", args: []string{"a"}},
		{name: "second", args: []string{"b"}},
	}
	var calls []fakeCall
	fakeCommands(t, []string{"first", "second"}, recordingRunner(
		&calls,
		nil,
		map[string]string{"first": "one", "second": "two"},
	))

	got, err := runFirstText(cands, "")
	if err != nil || got != "one" {
		t.Fatalf("runFirstText() = (%q, %v), want (%q, nil)", got, err, "one")
	}
	if len(calls) != 1 || calls[0].name != "first" {
		t.Fatalf("calls = %#v, want only the first candidate", calls)
	}
}

func TestRunFirstTextEmptyOutputIsValid(t *testing.T) {
	cands := []cmdSpec{{name: "first"}, {name: "second"}}
	var calls []fakeCall
	fakeCommands(t, []string{"first", "second"}, recordingRunner(
		&calls,
		nil,
		map[string]string{"first": "", "second": "unexpected"},
	))

	got, err := runFirstText(cands, "")
	if err != nil {
		t.Fatalf("runFirstText() error = %v, want nil for an empty clipboard", err)
	}
	if got != "" {
		t.Fatalf("runFirstText() = %q, want an empty string", got)
	}
	if len(calls) != 1 || calls[0].name != "first" {
		t.Fatalf("calls = %#v, want only the first candidate", calls)
	}
}

func TestRunFirstTextNoneAvailable(t *testing.T) {
	cands := []cmdSpec{{name: "missing-one"}, {name: "missing-two"}}
	called := false
	fakeCommands(t, nil, func(string, []string, string) (string, error) {
		called = true
		return "unexpected", nil
	})

	got, err := runFirstText(cands, "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("runFirstText() error = %v, want ErrUnavailable", err)
	}
	if got != "" {
		t.Fatalf("runFirstText() = %q, want an empty string", got)
	}
	if called {
		t.Fatal("runCmd was called even though no candidate was found on PATH")
	}
}

func TestRunFirstTextAllCandidatesFail(t *testing.T) {
	cands := []cmdSpec{{name: "first"}, {name: "second"}, {name: "third"}}
	var calls []fakeCall
	fakeCommands(t, []string{"first", "second", "third"}, recordingRunner(
		&calls,
		map[string]bool{"first": true, "second": true, "third": true},
		nil,
	))

	got, err := runFirstText(cands, "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("runFirstText() error = %v, want ErrUnavailable", err)
	}
	if got != "" {
		t.Fatalf("runFirstText() = %q, want an empty string", got)
	}
	var names []string
	for _, call := range calls {
		names = append(names, call.name)
	}
	want := []string{"first", "second", "third"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("called %v, want %v", names, want)
	}
}

func TestRunFirstTextNoCandidates(t *testing.T) {
	got, err := runFirstText(nil, "")
	if !errors.Is(err, ErrUnavailable) || got != "" {
		t.Fatalf("runFirstText(nil) = (%q, %v), want (\"\", ErrUnavailable)", got, err)
	}
}

func TestRunFirstWritePassesStdin(t *testing.T) {
	cands := []cmdSpec{
		{name: "wl-copy"},
		{name: "xclip", args: []string{"-selection", "clipboard", "-in"}},
	}
	var calls []fakeCall
	// The first available writer fails; the second must receive the text.
	fakeCommands(t, []string{"wl-copy", "xclip"}, recordingRunner(
		&calls,
		map[string]bool{"wl-copy": true},
		map[string]string{"xclip": "ignored stdout"},
	))

	text := "hello 世界\nsecond line"
	if err := runFirstWrite(cands, text); err != nil {
		t.Fatalf("runFirstWrite() error = %v, want nil", err)
	}
	want := []fakeCall{
		{name: "wl-copy", stdin: text},
		{name: "xclip", args: []string{"-selection", "clipboard", "-in"}, stdin: text},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestRunFirstWriteEmptyTextStillRuns(t *testing.T) {
	cands := []cmdSpec{{name: "xclip", args: []string{"-selection", "clipboard", "-in"}}}
	var calls []fakeCall
	fakeCommands(t, []string{"xclip"}, recordingRunner(&calls, nil, nil))

	if err := runFirstWrite(cands, ""); err != nil {
		t.Fatalf("runFirstWrite() error = %v, want nil", err)
	}
	if len(calls) != 1 || calls[0].stdin != "" {
		t.Fatalf("calls = %#v, want one call with empty stdin", calls)
	}
}

func TestRunFirstWriteUnavailable(t *testing.T) {
	fakeCommands(t, nil, func(string, []string, string) (string, error) {
		t.Fatal("runCmd should not be called when no candidate is on PATH")
		return "", nil
	})
	if err := runFirstWrite([]cmdSpec{{name: "wl-copy"}}, "text"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("runFirstWrite() error = %v, want ErrUnavailable", err)
	}
}

// TestCommandBackendWiring checks that the exported API reaches runCmd through
// the platform candidates. It is skipped on Windows, whose backend is Win32.
func TestCommandBackendWiring(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("only command-backed platforms use runCmd for the exported API")
	}

	available := []string{"pbpaste", "pbcopy", "wl-paste", "wl-copy", "xclip", "xsel"}
	outputs := map[string]string{"pbpaste": "darwin-paste", "wl-paste": "linux-paste"}
	var calls []fakeCall
	fakeCommands(t, available, recordingRunner(&calls, nil, outputs))

	got, err := ReadText()
	if err != nil {
		t.Fatalf("ReadText() error = %v", err)
	}
	wantText, wantReadCmd := "linux-paste", "wl-paste"
	if runtime.GOOS == "darwin" {
		wantText, wantReadCmd = "darwin-paste", "pbpaste"
	}
	if got != wantText {
		t.Fatalf("ReadText() = %q, want %q", got, wantText)
	}
	if len(calls) != 1 || calls[0].name != wantReadCmd {
		t.Fatalf("read calls = %#v, want only %q", calls, wantReadCmd)
	}

	calls = nil
	if err := WriteText("payload"); err != nil {
		t.Fatalf("WriteText() error = %v", err)
	}
	wantWriteCmd := "wl-copy"
	if runtime.GOOS == "darwin" {
		wantWriteCmd = "pbcopy"
	}
	if len(calls) != 1 || calls[0].name != wantWriteCmd || calls[0].stdin != "payload" {
		t.Fatalf("write calls = %#v, want %q with stdin %q", calls, wantWriteCmd, "payload")
	}
}

func TestDefaultRunCmdCapturesOutputAndFeedsStdin(t *testing.T) {
	oldExec := execCommand
	t.Cleanup(func() { execCommand = oldExec })
	execCommand = func(string, ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestClipboardHelperProcess$")
		cmd.Env = append(os.Environ(), "OEN_CLIPBOARD_HELPER=1")
		return cmd
	}

	const text = "payload ✓ 中文"
	got, err := defaultRunCmd("ignored", nil, text)
	if err != nil {
		t.Fatalf("defaultRunCmd() error = %v", err)
	}
	if want := "echo:" + text; got != want {
		t.Fatalf("defaultRunCmd() = %q, want %q", got, want)
	}
}

// TestClipboardHelperProcess is the child process used by
// TestDefaultRunCmdCapturesOutputAndFeedsStdin.
func TestClipboardHelperProcess(t *testing.T) {
	if os.Getenv("OEN_CLIPBOARD_HELPER") != "1" {
		return
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read stdin:", err)
		os.Exit(2)
	}
	fmt.Fprintf(os.Stdout, "echo:%s", data)
	os.Exit(0)
}

// TestRealClipboardRoundTrip touches the real OS clipboard and is opt-in so
// ordinary test runs do not depend on a desktop session.
func TestRealClipboardRoundTrip(t *testing.T) {
	if os.Getenv("OEN_TEST_CLIPBOARD") != "1" {
		t.Skip("set OEN_TEST_CLIPBOARD=1 to exercise the real system clipboard")
	}

	original, originalErr := ReadText()
	t.Cleanup(func() {
		if originalErr == nil {
			_ = WriteText(original)
		}
	})

	const text = "one-editor clipboard ✓ 中文"
	if err := WriteText(text); err != nil {
		t.Fatalf("WriteText() error = %v", err)
	}
	got, err := ReadText()
	if err != nil {
		t.Fatalf("ReadText() error = %v", err)
	}
	if got != text {
		t.Fatalf("ReadText() = %q, want %q", got, text)
	}
}
