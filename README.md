# kukijar

Follow what people learn, not everything they post. People keep learning tracks and post short
"kukis" to them; readers follow a person's tracks, react and save. A Go + templ + htmx app on
Postgres, with Supabase for sign-in and image storage. (The repo and Go module are still named
kukilog.)

## Run it locally

Needs Go (see `go.mod`) and Docker.

### Quick start: signed in as a sample user, no Supabase needed

```bash
cp .env.example .env     # set SESSION_COOKIE_SECRET (openssl rand -hex 32); DEV_LOGIN=true is already in it
make seed                # starts Postgres, adds sample people, tracks, kukis, reactions and follows
make dev                 # generates code and runs the app on :8080
```

Then open <http://localhost:8080/dev/login>. It signs you in as **Orkan** (`@orkan`), the sample user:
his tracks have kukis with reactions (one with a Slop), and other sample people follow him, so the
author-only screens (who reacted, followers) have something in them.

- `/dev/login?as=truiz` signs in as another seeded person (`truiz`, `lena`, `meichen`, `priya`,
  `jweber`, or any handle in your local database).
- `/dev/login?next=/p/seed-post-01` opens a page right after signing in.
- The sign-in page also shows a "Sign in as Orkan (local sample user)" button. Sign out works as usual.

Without the Supabase values, GitHub/Google sign-in and image uploads don't work; everything else does.

**This never works in production.** `DEV_LOGIN` is off unless set, the deploy never sets it, and the
app refuses to start with `DEV_LOGIN=true` unless `APP_URL` is `http://localhost` or
`http://127.0.0.1`. With it off, `/dev/login` doesn't exist and the sample-login cookie is ignored.

### With real sign-in

Fill in the Supabase values in `.env` (see [Supabase setup](#supabase-setup)) and run `make dev`.
GitHub, Google and (when enabled) magic-link sign-in then work on localhost too. You can keep
`DEV_LOGIN=true` alongside them, or set it to `false`.

Or run everything in containers: `docker compose up --build`.

### Tests and other commands

`make test` starts the compose Postgres and runs every test; each test gets its own schema. A plain
`go test ./...` without `TEST_DATABASE_URL` skips the database tests.

Demo data: `make seed` adds people, tracks, kukis, reactions and follows across fields, and makes
every local account follow some of them. Running it again is safe. It refuses to run against a
non-local database.

Other commands: `make generate` (templ + sqlc), `make build`, `make migrate`
(the app also migrates itself on startup).

## Sign-in setup

The app signs people in with GitHub and Google itself and keeps its own session cookie, signed with
`SESSION_COOKIE_SECRET` (changing that secret signs everyone out). Set all four OAuth variables or none.

- **GitHub**: GitHub → Settings → Developer settings → OAuth Apps → New. Homepage `APP_URL`, callback
  `{APP_URL}/auth/github/callback`. A GitHub OAuth app has one callback, so localhost needs its own app
  (or use `DEV_LOGIN`). Copy the client ID and a client secret into `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`.
- **Google**: in Google Cloud, configure the consent screen (scopes `openid`, `email`, `profile`,
  publishing status *In production*) and create a *Web application* OAuth client. Redirect URIs:
  `{APP_URL}/auth/google/callback` and `http://localhost:8080/auth/google/callback`. Copy the client
  ID and secret into `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`.

A GitHub or Google account signs in as the person who already used it (the `identities` table). A new
account with the same verified email as an existing one signs in as that same person.

## Supabase setup (image storage)

1. **Keys** (Project Settings → API): copy the project URL and the `service_role` key into
   `SUPABASE_URL` and `SUPABASE_SERVICE_ROLE_KEY`. The service role key is only used server-side, for uploading images.
2. **Storage**: create a **public** bucket named `media` (or set `SUPABASE_STORAGE_BUCKET`).
3. **Data API**: turn off the Data API for the `public` schema (or keep it on: every table has RLS
   enabled with no policies, so the anon key can't read app tables).
4. **Database** (production only): use the pooler connection string in session mode as
   `DATABASE_URL`. Locally the compose Postgres is fine; storage still uses Supabase.

## Deploy

Deploys are manual: GitHub → Actions → **deploy** → Run workflow. The job runs the tests, copies the
app's settings from the repo's secrets and variables to Railway, builds this commit on Railway, and
waits until `APP_URL/healthz?db=1` serves it (the `X-App-Version` header). Pushing to `main` deploys
nothing. `railway.json` sets the `/healthz` check, restart-on-failure and the EU West region.

One-time setup:

1. Railway: a project with an **empty** service named `web` (don't connect the GitHub repo, or every
   push deploys). Generate its domain (port 8080) and create a project token for `production`.
2. GitHub → Settings → Secrets and variables → Actions:
   - Secrets: `RAILWAY_TOKEN`, `DATABASE_URL` (Supabase session pooler, port 5432),
     `SUPABASE_SERVICE_ROLE_KEY`, `SESSION_COOKIE_SECRET`, `CRON_SECRET` (`openssl rand -hex 32` each),
     `OAUTH_GITHUB_CLIENT_SECRET`, `GOOGLE_CLIENT_SECRET`.
   - Variables: `APP_URL` (the Railway domain), `SUPABASE_URL`, `OAUTH_GITHUB_CLIENT_ID`, `GOOGLE_CLIENT_ID`;
     optional `RAILWAY_SERVICE` (default `web`), `SUPABASE_STORAGE_BUCKET` (default `media`).
     GitHub refuses repo secrets and variables whose names start with `GITHUB_`, hence the `OAUTH_` prefix;
     the workflow passes them to Railway as `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`.

The `cron` workflow (keeps Supabase awake, runs daily jobs) is manual-only for now and uses the same
`APP_URL` and `CRON_SECRET`.

## Layout

`internal/feature/*` holds the rules (one package per feature, tested against Postgres),
`internal/adapter/web` only parses requests, calls a service and renders templ,
`internal/platform/*` is shared plumbing (config, auth, db, markdown, storage, logging).
