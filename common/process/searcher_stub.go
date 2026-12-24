//go:build !linux && !windows && !darwin

package process

import (
	"os"
)

func NewSearcher(_ Config) (Searcher, error) {
	return nil, os.ErrInvalid
}

func FindRunning(paths []string) ([]string, error) {
	return nil, os.ErrInvalid
}
