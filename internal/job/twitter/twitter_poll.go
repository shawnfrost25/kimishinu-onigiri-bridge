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
	"kimishinu/internal/normalize"
	"kimishinu/internal/observability"
	"log/slog"
	"net/http"
	"time"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.opentelemetry.io/otel"
)

type TwitterPollWorker struct {
	river.WorkerDefaults[TwitterPollArgs]
	Pool        *pgxpool.Pool
	Queries     *db.Queries
	RiverClient *river.Client[pgx.Tx]
	HttpClient  http.Client
	ApiKey      string
	Metrics     *observability.Metrics
}

type User struct {
	Username    string
	Id          string
	Keywords    []string
	Handlername string
	Tier        string
}

// FIND DOCUMENTATION: https://docs.x.com/x-api/posts/search/integrate/build-a-query#adding-a-query-to-your-request
const TWTURI string = "https://api.x.com/2/users/%s/tweets?max_results=5&since_id=%s&post.fields=id,text,entities,created_at"

var twtKeywords = []string{"きみが死ぬまで恋をしたい", "きみ死ぬ", "きみ死ぬアニメ", "kimigashinumadekoiwoshitai", "kimishinu", "kimishinuanime"}

var Users = []User{
	{Username: "aooont", Id: "207978313", Handlername: "aooont", Tier: "fast"},
	{Username: "kimishinu", Id: "1407707676478304257", Handlername: "kimishinu", Tier: "fast"},
	{Username: "anime_kimishinu", Id: "1896162868065898496", Handlername: "anime_kimishinu", Tier: "fast"},
	{Username: "kimishinu_event", Id: "2068663723712204800", Handlername: "kimishinu_event", Tier: "medium"},
	{Username: "mup_contents", Id: "3085881987", Handlername: "mup_contents", Tier: "slow"},
	{Username: "kotobukiyas", Id: "242610861", Keywords: twtKeywords, Handlername: "kotobukiyas", Tier: "medium"},
	{Username: "VSN_CHILLfigg", Id: "1908038975522263040", Keywords: twtKeywords, Handlername: "vsn_chillfigg", Tier: "slow"},
	{Username: "YuFu_toyomimasu", Id: "851261224582918144", Keywords: twtKeywords, Handlername: "yufu", Tier: "slow"},
	{Username: "roll2chan", Id: "1352546314043576320", Keywords: twtKeywords, Handlername: "roll2chan", Tier: "medium"},
	{Username: "ROLL2__", Id: "1105741549298581504", Keywords: twtKeywords, Handlername: "roll2", Tier: "medium"},
}

func (t *TwitterPollWorker) Work(ctx context.Context, job *river.Job[TwitterPollArgs]) error {
	currentTier := job.Args.Tier

	for _, user := range Users {
		if user.Tier != currentTier {
			continue
		}

		time.Sleep(5 * time.Second)
		err := normalize.WorkFunc[User]{
			F: func(ctx context.Context, u User) (bool, error) {
				return t.tWTKimishinu(ctx, u)
			},
			P: normalize.NewProm(t.Metrics),
		}.Run(ctx, user)
		if err != nil {
			slog.Error("Error occurred while polling Twitter", slog.String("error", err.Error()))
			return err
		}
	}
	return nil
}

func (t *TwitterPollWorker) tWTKimishinu(ctx context.Context, user User) (bool, error) {
	logger := slog.With(slog.String("op", "twt_kimishinu_fetch"), slog.String("account", user.Handlername))
	ctx = observability.SetLogger(ctx, logger)

	tracer := otel.Tracer("twitter_poll")

	sinceId, err := t.Queries.GetTwitterSinceIds(ctx, &user.Id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		err = failure.Wrap("twitter.db.fetch.since_id", err)
		return errlog.Database(ctx, user.Handlername+"_since_id", err), err
	}
	if sinceId == nil {
		sinceId = new("0")
	}

	finalURI := fmt.Sprintf(TWTURI, user.Id, *sinceId)

	op := func(reason string) string {
		return user.Handlername + "_" + reason
	}

	twtCtx, twtSpan := tracer.Start(ctx, "twitter.poll")
	defer twtSpan.End()

	poolCtx, poolSpan := tracer.Start(twtCtx, "twitter.http.pool.transaction")
	defer poolSpan.End()
	tx, err := t.Pool.Begin(poolCtx)
	if err != nil {
		err = failure.Wrap("twitter.http.pool.transaction.begin", err)
		return errlog.General(poolCtx, op("transaction_begin"), failure.InternalGeneralError, err), err
	}
	defer func() {
		if err := tx.Rollback(poolCtx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			logger.WarnContext(poolCtx, "Transaction rollback failed", "err", err)
		}
	}()

	qtx := t.Queries.WithTx(tx)

	requestCtx, requestSpan := tracer.Start(twtCtx, "twitter.http.request")
	defer requestSpan.End()
	reqT, err := http.NewRequest(http.MethodGet, finalURI, nil)
	if err != nil {
		err = failure.Wrap("twitter.http.fetch.request.create", err)
		return errlog.Internal(requestCtx, op("request_create"), failure.InternalGeneralError, err), err
	}
	reqT.Header.Set("Authorization", "Bearer "+t.ApiKey)

	respT, err := t.HttpClient.Do(reqT)
	if err != nil {
		err = failure.Wrap("twitter.http.fetch.request.send", err)
		return errlog.Internal(requestCtx, op("request_send"), failure.InternalGeneralError, err), err
	}
	defer func() {
		if err := respT.Body.Close(); err != nil {
			logger.WarnContext(requestCtx, "Closing response body failed", "err", err)
		}
	}()

	if respT.StatusCode != http.StatusOK {
		err = failure.InternalGeneral(op("request_status_code"), "unexpected status code: "+respT.Status)
		err = failure.Wrap("twitter.http.fetch.request.status_code", err)
		return errlog.Internal(requestCtx, op("request_status_code"), failure.InternalGeneralError, err), err
	}

	responseCtx, responseSpan := tracer.Start(twtCtx, "twitter.http.response.process")
	defer responseSpan.End()

	var TweetsResponse domain.TwtResponse
	err = sonic.ConfigDefault.NewDecoder(respT.Body).Decode(&TweetsResponse)
	if err != nil {
		err = failure.Wrap("twitter.json.fetch.response.decode", err)
		return errlog.Internal(responseCtx, op("response_decode"), failure.InternalGeneralError, err), err
	}

	if len(TweetsResponse.Data) == 0 {
		err := failure.NotFound(op("response_tweets"))
		err = failure.Wrap("twitter.http.fetch.response.no_tweets", err)
		errlog.Resource(responseCtx, op("response_tweets"), failure.NotFoundError, err)
		return false, err
	}

	TweetsResponse.Username = user.Username

	pureIds, err := eval.Deduplicate(responseCtx, twtKeywords, TweetsResponse, qtx)
	if err != nil {
		err = failure.Wrap("twitter.http.fetch.deduplicate", err)
		return errlog.Database(responseCtx, op("deduplicate"), err), err
	}
	if pureIds == nil {
		logger.Debug("No new tweets to send to Discord")
		return false, nil
	}

	riverCtx, riverSpan := tracer.Start(twtCtx, "twitter.river.discord.send")
	defer riverSpan.End()
	for _, id := range pureIds {
		gift := user.Username + "_" + id
		_, err := t.RiverClient.InsertTx(riverCtx, tx, &discordjob.DiscordSendArgs{
			Source:     "twitter",
			Identifier: gift,
		}, nil)
		if err != nil {
			err = failure.Wrap("twitter.river.discord.send.insert", err)
			return errlog.General(riverCtx, op("river_setup"), failure.InternalGeneralError, err), err
		}
	}

	err = qtx.InsertTwitterIds(ctx, db.InsertTwitterIdsParams{
		Ids:       pureIds,
		AccountID: &user.Id,
		SinceID:   &TweetsResponse.Meta.NewestId,
	})
	if err != nil {
		err = failure.Wrap("twitter.db.save.since_id", err)
		return errlog.Database(poolCtx, op("save_since_id"), err), err
	}

	err = tx.Commit(poolCtx)
	if err != nil {
		err = failure.Wrap("twitter.http.pool.transaction.commit", err)
		return errlog.General(poolCtx, op("transaction_commit"), failure.InternalGeneralError, err), err
	}

	logger.Info("Successfully sent data to Discord")
	return false, nil
}
