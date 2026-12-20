//go:build !windows && !darwin && !linux

package clipboard

func platformReadText() (string, error) {
	return "", ErrUnavailable
}

func platformWriteText(string) error {
	return ErrUnavailable
}
