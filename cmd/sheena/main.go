package main

import (
	"context"
	"errors"
	"fmt"
	db "kimishinu/internal/db/sqlc"
	"kimishinu/internal/error_handler/failure"
	discordjob "kimishinu/internal/job/discord"
	mangadex "kimishinu/internal/job/mangadex"
	twitter "kimishinu/internal/job/twitter"
	youtube "kimishinu/internal/job/youtube"
	"kimishinu/internal/observability"
	"kimishinu/internal/parameter"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"go.opentelemetry.io/otel"
	"golang.org/x/sync/errgroup"
)

func main() {
	ctx := context.Background()
	tracer := otel.Tracer("main")

	// We just created the parent span, everything starts from here
	rootCtx, parentSpan := tracer.Start(ctx, "main.start")
	defer parentSpan.End()

	otelCtx, otelSpan := tracer.Start(rootCtx, "main.otel.setup")
	defer otelSpan.End()
	otelLogCtx, otelLogSpan := tracer.Start(otelCtx, "main.log.otel.setup")
	defer otelLogSpan.End()
	loggerProv, err := observability.LoggerSetup(otelLogCtx)
	if err != nil {
		panic(failure.Wrap("main.otel.log.extractor.create", err))
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := loggerProv.Shutdown(shutdownCtx)
		if err != nil {
			panic(failure.Wrap("main.otel.log.provider.close", err))
		}
	}()

	otel.SetLoggerProvider(loggerProv)
	observability.LoggerNew("kimishinu-poll")

	otelTraceCtx, otelTraceSpan := tracer.Start(otelCtx, "main.otel.trace.setup")
	defer otelTraceSpan.End()
	traceProv, err := observability.TracerSetup(otelTraceCtx)
	if err != nil {
		panic(failure.Wrap("main.otel.trace.extractor.create", err))
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := traceProv.Shutdown(shutdown)
		if err != nil {
			panic(failure.Wrap("main.otel.trace.provider.close", err))
		}
	}()

	otel.SetTracerProvider(traceProv)

	_, envSpan := tracer.Start(rootCtx, "main.environment.variable.fetch")
	defer envSpan.End()

	env := os.Getenv("ENVIRONMENT")
	if env == "" {
		panic(failure.EmptyValue("ENVIRONMENT"))
	}

	c, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		err = failure.Wrap("yaotose.aws.config.load", err)
		panic(fmt.Errorf("failed to load AWS SDK config: %w", err))
	}

	ssmClient := ssm.NewFromConfig(c)

	p, err := parameter.NewOperation(parameter.Kimishinu, parameter.Env(env))
	if err != nil {
		panic(failure.Wrap("main.parameter.operation.create", err))
	}

	databaseURL, err := p.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       p.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if databaseURL == "" || err != nil {
		panic(failure.Wrap("main.parameter.fetch", errors.Join(failure.EmptyValue("DATABASE_URL"), err)))
	}

	youtubeAPI, err := p.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       p.FormatParameter("YOUTUBE_API"),
		Decryption: true,
	})
	if youtubeAPI == "" || err != nil {
		panic(failure.Wrap("main.parameter.fetch", errors.Join(failure.EmptyValue("YOUTUBE_API"), err)))
	}

	webhookURL, err := p.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       p.FormatParameter("WEBHOOK_URL"),
		Decryption: true,
	})
	if webhookURL == "" || err != nil {
		panic(failure.Wrap("main.parameter.fetch", errors.Join(failure.EmptyValue("WEBHOOK_URL"), err)))
	}

	twitterAPI, err := p.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       p.FormatParameter("TWITTER_API"),
		Decryption: true,
	})
	if twitterAPI == "" || err != nil {
		panic(failure.Wrap("main.parameter.fetch", errors.Join(failure.EmptyValue("TWITTER_API"), err)))
	}

	poolCtx, poolSpan := tracer.Start(rootCtx, "main.pool.connection.create")
	defer poolSpan.End()
	conf, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		panic(failure.Wrap("main.pool.connection.parse.url", err))
	}

	pool, err := pgxpool.NewWithConfig(poolCtx, conf)
	if err != nil {
		panic(failure.Wrap("main.pool.connection.create.from.config", err))
	}
	defer pool.Close()

	queries := db.New(pool)
	httpClient := http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   20,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	riverCtx, riverSpan := tracer.Start(rootCtx, "main.river.setup")
	defer riverSpan.End()

	riverSetupCtx, riverSetupSpan := tracer.Start(riverCtx, "main.river.setup.create")
	defer riverSetupSpan.End()

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		panic(failure.Wrap("main.river.migrator.create", err))
	}

	_, err = migrator.Migrate(riverSetupCtx, rivermigrate.DirectionUp, nil)
	if err != nil {
		panic(failure.Wrap("main.river.migrator.migrate", err))
	}

	periodicJobs := []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(10*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return youtube.YoutubePollArgs{Tier: "fast"}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(1*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return youtube.YoutubePollArgs{Tier: "slow"}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(10*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return twitter.TwitterPollArgs{Tier: "fast"}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(30*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return twitter.TwitterPollArgs{Tier: "medium"}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(1*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return twitter.TwitterPollArgs{Tier: "slow"}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(30*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return mangadex.MangadexPollArgs{Tier: "medium"}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
	}

	reg := observability.NewMetricsRegistry()
	workers := river.NewWorkers()

	// Think of this process as actually giving the values to "Worker" - so it can run normally
	discordWorker := &discordjob.DiscordSendWorker{
		WebhookURL: webhookURL,
		HttpClient: httpClient,
		Metrics:    observability.NewMetricsDeclaration("discord_send_job").NewMetrics(reg),
	}
	youtubeWorker := &youtube.YoutubePollWorker{
		ApiKey:     youtubeAPI,
		Pool:       pool,
		Queries:    queries,
		HttpClient: httpClient,
		// To avoid the chicken-and-egg problem, we simply let it "nil" for now, and we will add it later
		Metrics: observability.NewMetricsDeclaration("youtube_poll_job").NewMetrics(reg),
	}
	twitterWorker := &twitter.TwitterPollWorker{
		ApiKey:     twitterAPI,
		Pool:       pool,
		Queries:    queries,
		HttpClient: httpClient,
		Metrics:    observability.NewMetricsDeclaration("twitter_poll_job").NewMetrics(reg),
	}
	mangadexWorker := &mangadex.MangadexPollWorker{
		Pool:       pool,
		Queries:    queries,
		HttpClient: httpClient,
		Metrics:    observability.NewMetricsDeclaration("mangadex_poll_job").NewMetrics(reg),
	}

	river.AddWorker(workers, mangadexWorker)
	river.AddWorker(workers, twitterWorker)
	river.AddWorker(workers, discordWorker)
	river.AddWorker(workers, youtubeWorker)

	_, riverRunSpan := tracer.Start(riverCtx, "main.river.run")
	defer riverRunSpan.End()
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Workers: workers,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {
				MaxWorkers: 15,
			},
		},
		PeriodicJobs: periodicJobs,
	})
	if err != nil {
		panic(failure.Wrap("main.river.client.create", err))
	}

	// we added it a value via pointer
	youtubeWorker.RiverClient = riverClient
	twitterWorker.RiverClient = riverClient
	mangadexWorker.RiverClient = riverClient

	_, promSpan := tracer.Start(riverCtx, "main.prometheus.metrics.setup")
	defer promSpan.End()

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	metricsServer := http.Server{Addr: ":2112", Handler: mux, ReadHeaderTimeout: 3 * time.Second}

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	g, errCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		if err := riverClient.Start(errCtx); err != nil {
			if errCtx.Err() != nil && errors.Is(err, context.Canceled) {
				return nil
			}
			return fmt.Errorf("failed to start River: %w", err)
		}
		<-riverClient.Stopped()
		return nil
	})

	g.Go(func() error {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("failed to serve Prometheus metrics: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-errCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return metricsServer.Shutdown(shutdownCtx)
	})

	if err := g.Wait(); err != nil {
		panic(err)
	}
}
