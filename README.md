# kukijar

Follow what people learn, not everything they post. People keep learning tracks and post short
"kukis" to them; readers follow a person's tracks, react and save. A Go + templ + htmx app on
Postgres, with Supabase for sign-in and image storage. (The repo and Go module are still named
kukilog.)

## Run it locally

Needs Go (see `go.mod`) and Docker.

### Quick start

```bash
cp .env.example .env     # set SESSION_COOKIE_SECRET (openssl rand -hex 32) and the four OAuth values
make seed                # starts Postgres, adds sample people, tracks, kukis, reactions and follows
make dev                 # generates code and runs the app on :8080
```

Sign in at <http://localhost:8080/login> with GitHub or Google. Both OAuth apps list
`http://localhost:8080/auth/{github,google}/callback` (see [Sign-in setup](#sign-in-setup)). Your account
is a new person, separate from the seeded sample people; follow some of them to fill your feed.
Without the Supabase values, image uploads don't work; everything else does.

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
  `{APP_URL}/auth/github/callback`. Add `http://localhost:8080/auth/github/callback` too for local sign-in. Copy the client ID and a client secret into `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`.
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
4. **Database**: not Supabase. Production uses Railway Postgres (see Deploy); locally the compose
   Postgres is fine. Storage still uses Supabase.

## Deploy

Deploys are manual: GitHub → Actions → **deploy** → Run workflow. The job runs the tests, copies the
app's settings from the repo's secrets and variables to Railway, builds this commit on Railway, and
waits until `APP_URL/healthz?db=1` serves it (the `X-App-Version` header). Pushing to `main` deploys
nothing. `railway.json` sets the `/healthz` check, restart-on-failure and the EU West region.

One-time setup:

1. Railway: a project with an **empty** service named `web` (don't connect the GitHub repo, or every
   push deploys). Generate its domain (port 8080) and create a project token for `production`.
   Add a Postgres service to the same project and set `web`'s variable `DATABASE_URL` to
   `${{Postgres.DATABASE_URL}}` (the private address; the workflow doesn't touch it).
2. GitHub → Settings → Secrets and variables → Actions:
   - Secrets: `RAILWAY_TOKEN`, `SUPABASE_SERVICE_ROLE_KEY`, `SESSION_COOKIE_SECRET`, `CRON_SECRET` (`openssl rand -hex 32` each),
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
