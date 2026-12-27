package discordjob

import (
	"context"
	"kimishinu/internal/discord"
	"kimishinu/internal/error_handler/errlog"
	"kimishinu/internal/error_handler/failure"
	"kimishinu/internal/normalize"
	"kimishinu/internal/observability"
	"net/http"

	"github.com/riverqueue/river"
)

// Think of this as Args, but here we store data that never changes, as example, the webhook, the logger is pretty much identical, etc...
type DiscordSendWorker struct {
	// WorkerDefaults expect inside '[]' an interface, the name is 'JobArgs' - the interface expects Kind() - exactly what we do, we pass xxxArgs as the struct (which hold data that we can use), while Kind() satisfy the contract
	river.WorkerDefaults[DiscordSendArgs]
	WebhookURL string
	HttpClient http.Client
	Metrics    *observability.Metrics
}

// river.Job let us fetch the data it already stored when starting this, meaning that is "identifier" and "source" got filled with data, it will automatically get them - meaning you can use them here
func (w *DiscordSendWorker) Work(ctx context.Context, job *river.Job[DiscordSendArgs]) error {
	return normalize.WorkFunc[DiscordSendArgs]{
		F: func(ctx context.Context, args DiscordSendArgs) (bool, error) {
			return w.send(ctx, args)
		},
		P: normalize.NewProm(w.Metrics),
	}.Run(ctx, job.Args)
}

func (w *DiscordSendWorker) send(ctx context.Context, args DiscordSendArgs) (bool, error) {
	bodyBytes, err := discord.ConvertToDiscordFormat(args.Source, args.Identifier)
	if err != nil {
		return errlog.Internal(ctx, "discord_format", failure.InternalGeneralError, err), err
	}

	d := discord.New(w.HttpClient, w.WebhookURL)

	err = d.Send(bodyBytes)
	if err != nil {
		return errlog.Internal(ctx, "discord_send", failure.InternalGeneralError, err), err
	}

	return false, nil
}
