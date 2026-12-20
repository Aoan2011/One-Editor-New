//go:build darwin

package clipboard

var (
	darwinReadCandidates = []cmdSpec{
		{name: "pbpaste"},
	}
	darwinWriteCandidates = []cmdSpec{
		{name: "pbcopy"},
	}
)

func platformReadText() (string, error) {
	return runFirstText(darwinReadCandidates, "")
}

func platformWriteText(text string) error {
	return runFirstWrite(darwinWriteCandidates, text)
}
