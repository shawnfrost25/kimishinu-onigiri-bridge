package job

import (
	"context"
	"errors"
	"fmt"
	db "kimishinu/internal/db/sqlc"
	"kimishinu/internal/domain"
	"kimishinu/internal/error_handler/errlog"
	"kimishinu/internal/error_handler/failure"
	eval "kimishinu/internal/eval"
	discordjob "kimishinu/internal/job/discord"
	normalize "kimishinu/internal/normalize"
	"kimishinu/internal/observability"
	"log/slog"
	"net/http"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.opentelemetry.io/otel"
)

type Channel struct {
	PlaylistId  string
	ChannelName string
	Keywords    []string
	HandlerName string
	Tier        string
}

var keywords = []string{"きみが死ぬまで恋をしたい", "iwanttoloveyoutillyourdyingday", "kimigashinumadekoiwoshitai", "kimishinu", "きみ死ぬ"}

var Channels = []Channel{
	{PlaylistId: "UU2QDgMJWRQHEJYyVX3Rt08w", ChannelName: "Ichijinsha PV", Keywords: keywords, HandlerName: "ichijinsha", Tier: "fast"},
	{PlaylistId: "UUyUhtF50BuUjr2jOhxF3IjQ", ChannelName: "ReoNa Official", Keywords: keywords, HandlerName: "reona", Tier: "slow"},
	{PlaylistId: "UUevPX0DXUiKmgH8o19NrE5w", ChannelName: "Infinite Channel", Keywords: keywords, HandlerName: "infinite", Tier: "fast"},
}

const URI = "https://www.googleapis.com/youtube/v3/playlistItems?part=snippet,contentDetails&maxResults=10&playlistId="

type YoutubePollWorker struct {
	river.WorkerDefaults[YoutubePollArgs]
	ApiKey      string
	Pool        *pgxpool.Pool
	Queries     *db.Queries
	HttpClient  http.Client
	RiverClient *river.Client[pgx.Tx]
	Metrics     *observability.Metrics
}

func YTNew(apiKey string, pool *pgxpool.Pool, queries *db.Queries, httpClient *http.Client, riverClient *river.Client[pgx.Tx], metrics *observability.Metrics) *YoutubePollWorker {
	return &YoutubePollWorker{
		ApiKey:      apiKey,
		Pool:        pool,
		Queries:     queries,
		HttpClient:  *httpClient,
		RiverClient: riverClient,
		Metrics:     metrics,
	}
}

func (w *YoutubePollWorker) Work(ctx context.Context, job *river.Job[YoutubePollArgs]) error {
	currentTier := job.Args.Tier
	for _, ch := range Channels {
		if currentTier != ch.Tier {
			continue
		}
		err := normalize.WorkFunc[Channel]{
			F: func(ctx context.Context, c Channel) (bool, error) {
				return w.ytKimishinuPoll(ctx, c)
			},
			P: normalize.NewProm(w.Metrics),
		}.Run(ctx, ch)
		if err != nil {
			slog.Error("Error occurred while polling YouTube", slog.String("error", err.Error()))
			return err
		}
	}
	return nil
}

func (w *YoutubePollWorker) ytKimishinuPoll(ctx context.Context, ch Channel) (bool, error) {
	tracer := otel.Tracer("youtube_poll")
	polish := func(s string) string {
		return strings.ToLower(strings.ReplaceAll(s, " ", "_"))
	}
	logger := slog.With(slog.String("op", "yt_kimishinu_poll"), slog.String("channel", polish(ch.ChannelName)))
	ctx = observability.SetLogger(ctx, logger)
	ytPollCtx, ytPollSpan := tracer.Start(ctx, "youtube.poll")
	defer ytPollSpan.End()
	logger.Debug("Fetching from Youtube API", slog.String("channel", ch.ChannelName))

	op := func(reason string) string {
		return ch.HandlerName + "_" + reason
	}

	poolCtx, poolSpan := tracer.Start(ytPollCtx, "youtube.http.pool.transaction")
	defer poolSpan.End()
	tx, err := w.Pool.Begin(poolCtx)
	if err != nil {
		err = failure.Wrap("youtube.http.pool.transaction.begin", err)
		return errlog.General(poolCtx, op("transaction_begin"), failure.InternalGeneralError, err), err
	}
	defer func() {
		if err := tx.Rollback(poolCtx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			logger.WarnContext(poolCtx, "Transaction rollback failed", "err", err)
		}
	}()

	qtx := w.Queries.WithTx(tx)

	finalURI := URI + ch.PlaylistId

	requestCtx, requestSpan := tracer.Start(ytPollCtx, "youtube.http.request")
	defer requestSpan.End()
	reqI, err := http.NewRequest(http.MethodGet, finalURI, nil)
	if err != nil {
		err = failure.Wrap("youtube.http.fetch.request.create", err)
		return errlog.Internal(requestCtx, op("request_create"), failure.InternalGeneralError, err), err
	}
	reqI.Header.Set("Accept", "application/json")
	reqI.Header.Set("X-Goog-Api-Key", w.ApiKey)

	reqI = reqI.WithContext(requestCtx)
	logger.Debug("Sending request to Youtube API", slog.String("url", finalURI))
	respI, err := w.HttpClient.Do(reqI)
	requestSpan.End()
	if err != nil {
		err = failure.Wrap("youtube.http.fetch.request.send", err)
		return errlog.Internal(requestCtx, op("request_send"), failure.InternalGeneralError, err), err
	}
	defer func() {
		if err := respI.Body.Close(); err != nil {
			logger.WarnContext(requestCtx, "Closing response body failed", "err", err)
		}
	}()

	if respI.StatusCode != http.StatusOK {
		err = failure.InternalGeneral(op("request_status_code"), fmt.Sprintf("unexpected status code: %d", respI.StatusCode))
		err = failure.Wrap("youtube.http.fetch.request.status_code", err)
		return errlog.Internal(requestCtx, op("request_status_code"), failure.InternalGeneralError, err), err
	}

	responseCtx, responseSpan := tracer.Start(ytPollCtx, "youtube.http.response.process")
	defer responseSpan.End()
	var videoResp domain.VideoResp
	logger.Debug("Decoding response from Youtube API")
	err = sonic.ConfigDefault.NewDecoder(respI.Body).Decode(&videoResp)
	if err != nil {
		err = failure.Wrap("youtube.http.fetch.response.decode", err)
		return errlog.Internal(responseCtx, op("response_decode"), failure.InternalGeneralError, err), err
	}

	if len(videoResp.Items) == 0 {
		err = failure.InternalGeneral(op("response"), "no items found in response")
		err = failure.Wrap("youtube.http.fetch.response.no_items", err)
		errlog.Resource(responseCtx, op("response_no_items"), failure.NotFoundError, err)
		return false, err
	}

	logger.Debug("Processing items from Youtube API response", slog.Int("item_count", len(videoResp.Items)))
	pureIds, err := eval.Deduplicate(responseCtx, keywords, videoResp, qtx)
	if err != nil {
		err = failure.Wrap("youtube.http.fetch.deduplicate", err)
		return errlog.Database(responseCtx, op("deduplicate"), err), err
	}
	if pureIds == nil {
		logger.Debug("No new videos to send to Discord")
		return false, nil
	}

	riverCtx, riverSpan := tracer.Start(ytPollCtx, "youtube.river.discord.enqueue")
	defer riverSpan.End()

	logger.Debug("Inserting new videos into River for Discord sending", slog.Int("new_video_count", len(pureIds)))
	// We don't do this to tell it "Run every 'x' minutes" - this is purely made for persistence
	for _, id := range pureIds {
		_, err = w.RiverClient.InsertTx(riverCtx, tx, discordjob.DiscordSendArgs{
			Source:     "youtube",
			Identifier: id,
		}, nil)
		if err != nil {
			err = failure.Wrap("youtube.river.discord.send.insert", err)
			return errlog.General(riverCtx, op("river_setup"), failure.InternalGeneralError, err), err
		}
	}

	err = tx.Commit(poolCtx)
	if err != nil {
		err = failure.Wrap("youtube.http.pool.transaction.commit", err)
		return errlog.General(poolCtx, op("transaction_commit"), failure.InternalGeneralError, err), err
	}

	logger.Info("successfully sent data to discord")
	return false, nil
}
