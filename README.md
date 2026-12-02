# kukilog

Follow what people learn, not everything they post. A Go + templ + htmx app on Postgres, with
Supabase for sign-in and image storage.

## Run it locally

Needs Go (see `go.mod`) and Docker.

```bash
cp .env.example .env     # then fill in the Supabase values and secrets
make dev                 # starts Postgres in Docker, generates code, runs the app on :8080
```

Or run everything in containers: `docker compose up --build`.

Tests need a Postgres; `make test` uses the compose one. Each test gets its own schema.

Demo data: `make seed` adds people, tracks and posts across fields, and makes every local account
follow some of them (it refuses to run against a non-local database).

Other commands: `make generate` (templ + sqlc), `make build`, `make migrate`
(the app also migrates itself on startup).

## Supabase setup

1. **Keys** (Project Settings → API): copy the project URL, the `anon` key and the `service_role` key
   into `SUPABASE_URL`, `SUPABASE_ANON_KEY` and `SUPABASE_SERVICE_ROLE_KEY`. The service role key
   is only used server-side, for uploading images.
2. **JWT signing keys** (Project Settings → JWT Keys): the app verifies sessions with the project's
   public keys, so the project must use asymmetric signing keys (the default for new projects).
3. **Auth → URL configuration**: Site URL = `APP_URL`. Redirect URLs: `{APP_URL}/auth/callback`
   and `http://localhost:8080/auth/callback`.
4. **Auth → Providers**:
   - GitHub: create a GitHub OAuth app whose callback is the URL Supabase shows on that page.
   - Google: in Google Cloud, configure the consent screen (scopes `openid`, `email`, `profile`,
     publishing status *In production*) and create a *Web application* OAuth client. Authorized
     JavaScript origins: `APP_URL` and `http://localhost:8080`. Redirect URI: the callback URL
     Supabase shows. Paste the client ID and secret into Supabase.
   - Email: magic link only (no passwords). Keep `MAGIC_LINK_ENABLED=false` until there is a custom
     domain with SMTP; Supabase's built-in mailer only sends to your own team.
5. **Storage**: create a **public** bucket named `media` (or set `SUPABASE_STORAGE_BUCKET`).
6. **Data API**: turn off the Data API for the `public` schema (or keep it on: every table has RLS
   enabled with no policies, so the anon key can't read app tables).
7. **Database** (production only): use the pooler connection string in session mode as
   `DATABASE_URL`. Locally the compose Postgres is fine; auth and storage still use Supabase.

## Deploy

Deploys are manual: GitHub → Actions → **deploy** → Run workflow. The job runs the tests, copies the
app's settings from the repo's secrets and variables to Railway, builds this commit on Railway, and
waits until `APP_URL/healthz?db=1` serves it (the `X-App-Version` header). Pushing to `main` deploys
nothing. `railway.json` sets the `/healthz` check, restart-on-failure and the EU West region.

One-time setup:

1. Railway: a project with an **empty** service named `web` (don't connect the GitHub repo, or every
   push deploys). Generate its domain (port 8080) and create a project token for `production`.
2. GitHub → Settings → Secrets and variables → Actions:
   - Secrets: `RAILWAY_TOKEN`, `DATABASE_URL` (Supabase session pooler, port 5432), `SUPABASE_ANON_KEY`,
     `SUPABASE_SERVICE_ROLE_KEY`, `SESSION_COOKIE_SECRET`, `CRON_SECRET` (`openssl rand -hex 32` each).
   - Variables: `APP_URL` (the Railway domain), `SUPABASE_URL`; optional `RAILWAY_SERVICE` (default `web`),
     `SUPABASE_STORAGE_BUCKET` (default `media`), `MAGIC_LINK_ENABLED` (default `false`).
3. Supabase → Authentication → URL configuration: Site URL = `APP_URL`, redirect URL `{APP_URL}/auth/callback`.

The `cron` workflow (keeps Supabase awake, runs daily jobs) is manual-only for now and uses the same
`APP_URL` and `CRON_SECRET`.

## Layout

`internal/feature/*` holds the rules (one package per feature, tested against Postgres),
`internal/adapter/web` only parses requests, calls a service and renders templ,
`internal/platform/*` is shared plumbing (config, auth, db, markdown, storage, logging).
