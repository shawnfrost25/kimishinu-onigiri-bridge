package eval

import (
	"encoding/json"
	"testing"

	"kimishinu/internal/domain"
)

func TestMatchTweet(t *testing.T) {
	keywords := []string{"kimishinu", "きみ死ぬ"}
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"text":"KimiShinu news"}`, true},
		{`{"text":"News","entities":{"hashtags":[{"tag":"anime"},{"tag":"きみ死ぬ"}]}}`, true},
		{`{"text":"News","entities":{"hashtags":[{"tag":"KimiShinu"}]}}`, true},
		{`{"text":"News","entities":{"hashtags":[{"tag":"anime"}]}}`, false},
	} {
		var tweet domain.Data
		if err := json.Unmarshal([]byte(tc.body), &tweet); err != nil {
			t.Fatal(err)
		}
		if got := matchTweet(tweet, keywords); got != tc.want {
			t.Errorf("matchTweet(%s) = %t, want %t", tc.body, got, tc.want)
		}
	}
}
