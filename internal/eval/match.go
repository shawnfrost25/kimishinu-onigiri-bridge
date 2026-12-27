package eval

import (
	"kimishinu/internal/domain"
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

func matchTweet(tweet domain.Data, keywords []string) bool {
	text := tweet.Text
	for _, hashtag := range tweet.Entities.Hashtags {
		text += " #" + hashtag.Tag
	}
	return Match(text, keywords)
}
