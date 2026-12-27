package eval

import (
	"kimishinu/internal/normalize"
	"strings"
)

func Match(text string, keyword []string) bool {
	txt := normalize.Normalize(text)
	for _, k := range keyword {
		if k != "" && strings.Contains(txt, k) {
			return true
		}
	}

	return false
}
