package mangadex

import (
	"context"
	"errors"
	"fmt"
	db "kimishinu/internal/db/sqlc"
	discordjob "kimishinu/internal/job/discord"
	"kimishinu/internal/normalize"
	"kimishinu/internal/observability"
	"net/http"

	"kimishinu/internal/domain"
	"kimishinu/internal/error_handler/errlog"
	"kimishinu/internal/error_handler/failure"
	eval "kimishinu/internal/eval"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.opentelemetry.io/otel"

	"github.com/bytedance/sonic"
)

type MangadexPollWorker struct {
	river.WorkerDefaults[MangadexPollArgs]
	Pool        *pgxpool.Pool
	Queries     *db.Queries
	RiverClient *river.Client[pgx.Tx]
	HttpClient  http.Client
	Metrics     *observability.Metrics
}

const MDURI string = "https://api.mangadex.org/manga/%s/feed?limit=1&translatedLanguage%%5B%%5D=en&order%%5Bchapter%%5D=desc"

type Manga struct {
	ID          string
	Name        string
	HandlerName string
	Tier        string
}

var Mangas = []Manga{
	{ID: "0c44cf39-3d6c-4472-815b-9e163613cfe9", Name: "Kimi ga Shinu Made Koi wo Shitai", HandlerName: "kimishinu_main", Tier: "medium"},
}

func (m *MangadexPollWorker) Work(ctx context.Context, job *river.Job[MangadexPollArgs]) error {
	currentTier := job.Args.Tier

	for _, manga := range Mangas {
		if manga.Tier != currentTier {
			continue
		}

		err := normalize.WorkFunc[Manga]{
			F: func(ctx context.Context, item Manga) (bool, error) {
				return m.MDKimishinu(ctx, item)
			},
			P: normalize.NewProm(m.Metrics),
		}.Run(ctx, manga)
		if err != nil {
			return err
		}
	}

	return nil
}

func (m *MangadexPollWorker) MDKimishinu(ctx context.Context, manga Manga) (bool, error) {
	tracer := otel.Tracer("mangadex_poll")
	logger := slog.With(slog.String("op", "md_kimishinu_fetch"), slog.String("manga", manga.HandlerName))

	op := func(s string) string {
		return manga.HandlerName + "_" + s
	}

	ctx = observability.SetLogger(ctx, logger)

	mdCtx, mdSpan := tracer.Start(ctx, "mangadex.poll")
	defer mdSpan.End()

	poolCtx, poolSpan := tracer.Start(mdCtx, "mangadex.http.pool.transaction")
	defer poolSpan.End()
	tx, err := m.Pool.Begin(poolCtx)
	if err != nil {
		err = failure.Wrap("mangadex.http.pool.transaction.begin", err)
		return errlog.General(poolCtx, op("transaction_begin"), failure.InternalGeneralError, err), err
	}
	defer func() {
		if err := tx.Rollback(poolCtx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			logger.WarnContext(poolCtx, "Transaction rollback failed", "err", err)
		}
	}()

	qtx := m.Queries.WithTx(tx)

	finalURI := fmt.Sprintf(MDURI, manga.ID)

	requestCtx, requestSpan := tracer.Start(mdCtx, "mangadex.http.request")
	defer requestSpan.End()
	reqM, err := http.NewRequest(http.MethodGet, finalURI, nil)
	if err != nil {
		err = failure.Wrap("mangadex.http.fetch.request.create", err)
		return errlog.General(requestCtx, op("request_create"), failure.InternalGeneralError, err), err
	}

	respM, err := m.HttpClient.Do(reqM)
	if err != nil {
		err = failure.Wrap("mangadex.http.fetch.request.send", err)
		return errlog.General(requestCtx, op("request_send"), failure.InternalGeneralError, err), err
	}
	defer func() {
		if err := respM.Body.Close(); err != nil {
			logger.WarnContext(requestCtx, "Closing response body failed", "err", err)
		}
	}()

	if respM.StatusCode != http.StatusOK {
		err := failure.InternalGeneral(op("response"), fmt.Sprintf("unexpected status code: %d", respM.StatusCode))
		err = failure.Wrap("mangadex.http.fetch.response.status_code", err)
		return errlog.General(requestCtx, op("response_status_code"), failure.InternalGeneralError, err), err
	}

	var mangaResp domain.MangaDexResp
	responseCtx, responseSpan := tracer.Start(mdCtx, "mangadex.http.response.process")
	defer responseSpan.End()
	err = sonic.ConfigDefault.NewDecoder(respM.Body).Decode(&mangaResp)
	if err != nil {
		err = failure.Wrap("mangadex.http.fetch.response.decode", err)
		return errlog.General(responseCtx, op("response_decode"), failure.InternalGeneralError, err), err
	}

	if mangaResp.Result != "ok" {
		err := failure.InternalGeneral(op("response"), "result is not ok")
		err = failure.Wrap("mangadex.http.fetch.response.result_not_ok", err)
		return errlog.General(responseCtx, op("response_result_not_ok"), failure.InternalGeneralError, err), err
	}

	if len(mangaResp.Data) == 0 {
		err := failure.InternalGeneral(op("response"), "no data found in response")
		err = failure.Wrap("mangadex.http.fetch.response.no_data", err)
		errlog.Resource(responseCtx, op("response_no_data"), failure.NotFoundError, err)
		return false, err
	}

	pureIds, err := eval.Deduplicate(responseCtx, nil, mangaResp.Data, qtx)
	if err != nil {
		err = failure.Wrap("mangadex.http.fetch.deduplicate", err)
		return errlog.Database(responseCtx, op("deduplicate"), err), err
	}
	if pureIds == nil {
		logger.Debug("No new mangas to send to Discord")
		return false, nil
	}

	riverCtx, riverSpan := tracer.Start(mdCtx, "mangadex.river.discord.send")
	defer riverSpan.End()
	for _, id := range pureIds {
		_, err := m.RiverClient.InsertTx(riverCtx, tx, &discordjob.DiscordSendArgs{
			Source:     "mangadex",
			Identifier: id,
		}, nil)
		if err != nil {
			err = failure.Wrap("mangadex.river.discord.send.insert", err)
			return errlog.General(riverCtx, op("river_setup"), failure.InternalGeneralError, err), err
		}
	}

	err = tx.Commit(poolCtx)
	if err != nil {
		err = failure.Wrap("mangadex.http.pool.transaction.commit", err)
		return errlog.General(poolCtx, op("transaction_commit"), failure.InternalGeneralError, err), err
	}

	logger.Info("successfully send data to discord")
	return false, nil
}
