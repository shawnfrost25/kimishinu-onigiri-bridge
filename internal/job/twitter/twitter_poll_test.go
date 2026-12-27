package job

import (
	"bytes"
	"context"
	"io"
	"kimishinu/internal/job/jobtest"
	"kimishinu/internal/testenv"
	"net/http"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	testenv.Main(m)
}

type twitterTrip struct{}

func (twitterTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := os.ReadFile("../testdata/twitter/aooont.json")
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func TestTwitterPollWorker(t *testing.T) {
	pool, queries := testenv.New(t)
	ctx := context.Background()
	user := Users[0]
	_, err := pool.Exec(ctx, "INSERT INTO twitter (id, account_id, since_id) VALUES ($1, $2, $1)", "2136000000000000000", user.Id)
	if err != nil {
		t.Fatalf("seeding previous Twitter cursor: %v", err)
	}

	worker := &TwitterPollWorker{
		Pool:        pool,
		Queries:     queries,
		RiverClient: jobtest.NewRiverClient(t, pool),
		HttpClient:  http.Client{Transport: twitterTrip{}},
		ApiKey:      "mock_key",
	}

	if _, err := worker.tWTKimishinu(ctx, user); err != nil {
		t.Fatalf("polling Twitter: %v", err)
	}

	sinceID, err := queries.GetTwitterSinceIds(ctx, &user.Id)
	if err != nil {
		t.Fatalf("reading Twitter cursor: %v", err)
	}
	const newestID = "2136780544738516995" // aooont.json meta.newest_id
	if sinceID == nil {
		t.Fatal("Twitter cursor is NULL")
	}
	if *sinceID != newestID {
		t.Fatalf("Twitter cursor = %q, want %q", *sinceID, newestID)
	}
}
