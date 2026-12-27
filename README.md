# kimishinu-onigiri-bridge

> *A tiny bridge for keeping up with everything KimiShinu.*

**kimishinu-onigiri-bridge** is a fan-made Discord bot for *Kimi ga Shinu made Koi o Shitai* (*I Want to Love You Till Your Dying Day*). It watches X, YouTube and MangaDex for new posts, videos and chapters, then sends links to a Discord channel through a webhook.

I built it because I love KimiShinu. Checking the same three sites all day was getting a little ridiculous.

## How to run it

Install Docker Compose, GNU Make and the Atlas CLI. You'll also need access to AWS Systems Manager (SSM) Parameter Store, a Discord webhook, a YouTube Data API key and an X API bearer token.

```bash
git clone https://github.com/shawnfrost25/kimishinu-onigiri-bridge.git
cd kimishinu-onigiri-bridge
```

### 1. Configure Compose

Create a `.env` file in the repository root. Use the AWS region where you store your parameters and credentials that can read and decrypt them.

```dotenv
ENVIRONMENT=staging
POSTGRES_PASSWORD=replace_with_a_local_password
PSQL_PASSWORD=${POSTGRES_PASSWORD}
PSQL_DATABASE=kimishinu
AWS_REGION=eu-north-1
AWS_ACCESS_KEY_ID=replace_me
AWS_SECRET_ACCESS_KEY=replace_me
AWS_SESSION_TOKEN=replace_me
```

The Makefile reads `PSQL_PASSWORD` and `PSQL_DATABASE` from the same file. If your password contains URL-reserved characters, set `PSQL_PASSWORD` to its URL-encoded form. Include `AWS_SESSION_TOKEN` only for temporary credentials. Keep `.env` out of version control.

### 2. Add the SSM parameters

Create these four `SecureString` parameters under `/kimishinu/kimishinu/staging/`. The repeated `kimishinu` is intentional. For `ENVIRONMENT=prod`, use `/kimishinu/kimishinu/prod/`.

| Parameter | Value |
| --- | --- |
| `DATABASE_URL` | `postgres://postgres:<password>@db:5432/kimishinu?sslmode=disable` |
| `WEBHOOK_URL` | Webhook URL for the Discord channel |
| `YOUTUBE_API` | YouTube Data API key |
| `TWITTER_API` | X API bearer token without the `Bearer ` prefix |

Replace `<password>` with the URL-encoded value of `POSTGRES_PASSWORD`. Keep `db` as the hostname so the backend can reach PostgreSQL inside Compose.

### 3. Start the bridge

Start PostgreSQL and apply the Atlas migrations before starting the backend. Repeat this step after pulling new migrations.

```bash
docker compose up -d --wait db
make atlas-apply
```

For the first run and subsequent starts, run the backend and PostgreSQL together.

```bash
docker compose up -d --build backend
docker compose logs -f backend
```

The bridge checks all sources on startup. A fresh database has no notification history, so the first poll may send several recent updates.

## What it checks

| Source | Polling interval |
| --- | --- |
| [X](internal/job/twitter/twitter_poll.go) | Every 10, 30 or 60 minutes, depending on the account |
| [YouTube](internal/job/youtube/youtube_poll.go) | Every 10 or 60 minutes, depending on the channel |
| [MangaDex](internal/job/mangadex/mangadex_poll.go) | Every 30 minutes |

The bridge filters posts and videos by keyword where needed. PostgreSQL tracks previously seen IDs, and River queues new matches for delivery to Discord.

## About the project

This is a non-commercial fan project. There are no subscriptions, paid features or requests for donations.

AI helped with the wording and structure of this README.
