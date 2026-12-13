<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="static/img/logo-white.svg">
    <img src="static/img/logo.svg" alt="kukijar logo: a jar with a bitten cookie cut out of it" width="96">
  </picture>
</p>

<h1 align="center">kukijar</h1>

Follow what people learn, not everything they post. People keep learning tracks and post short
"kukis" to them; readers follow a person's tracks, react and save. A track can carry a roadmap: a
checklist of steps the owner works through, with kukis posted to each step. Each reaction counts by
the reactor's trust, which rises with steady posting and falls when their kukis fold. In a book club
(a "read"), a host sets the chapters and a pace; members post kukis to each chapter as it opens.
A Go + templ + htmx app on Postgres, with images in an S3-compatible bucket, all on Railway.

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
Without the `BUCKET_*` values, image uploads don't work; everything else does.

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

## Mobile API

The mobile app talks to `/api/v1/` (contract: `api/openapi.yaml`) with Bearer tokens. Both app
sign-ins stay off until their variable is set:

- `MOBILE_REDIRECT_URL`: the app's URL scheme (e.g. `kukijar://auth`). GitHub and Google sign-in from
  the app runs the web OAuth flow in a browser sheet and hands back to this URL.
- `APPLE_BUNDLE_ID`: the iOS app's bundle ID, for Sign in with Apple. No Apple key or secret is needed.

## Image storage

Images live in a private S3-compatible bucket; the app serves them at `/media/<path>` with a one-year
cache, and post bodies store those relative URLs. Locally, fill the `BUCKET_*` values in `.env` from a
dev bucket (Railway bucket → Credentials), or leave them empty to run without uploads.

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
   Add a bucket too, and set `web`'s `BUCKET_ENDPOINT`, `BUCKET_REGION`, `BUCKET_NAME`,
   `BUCKET_ACCESS_KEY_ID` and `BUCKET_SECRET_ACCESS_KEY` as references to the bucket's credentials.
2. GitHub → Settings → Secrets and variables → Actions:
   - Secrets: `RAILWAY_TOKEN`, `SESSION_COOKIE_SECRET`, `CRON_SECRET` (`openssl rand -hex 32` each),
     `OAUTH_GITHUB_CLIENT_SECRET`, `GOOGLE_CLIENT_SECRET`.
   - Variables: `APP_URL` (the Railway domain), `OAUTH_GITHUB_CLIENT_ID`, `GOOGLE_CLIENT_ID`;
     optional `RAILWAY_SERVICE` (default `web`).
     GitHub refuses repo secrets and variables whose names start with `GITHUB_`, hence the `OAUTH_` prefix;
     the workflow passes them to Railway as `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`.

The `cron` workflow (ends probations, prunes old notifications, cleans up drafts and unused pictures, and does
the weekly trust update) runs daily at 03:17 UTC and uses the same `APP_URL` and `CRON_SECRET`.

## Layout

`internal/feature/*` holds the rules (one package per feature, tested against Postgres),
`internal/adapter/web` only parses requests, calls a service and renders templ,
`internal/adapter/api` does the same for the mobile app's JSON,
`internal/platform/*` is shared plumbing (config, auth, db, markdown, storage, logging).

## Logo

The mark is a jar with a bitten cookie cut out of it, so the background shows through. All files are in `static/img/`.

| File | Use |
|---|---|
| <img src="static/img/logo.svg" width="48" alt="Dark mark"> `logo.svg` | the mark on light backgrounds (`#16161A`) |
| `logo-white.svg` | the mark on dark backgrounds |
| <img src="static/img/favicon.svg" width="48" alt="App icon"> `favicon.svg` | favicon and app icon: a simpler mark for small sizes |
| <img src="static/img/og-home.png" width="160" alt="Home share card"> `og-home.png` | 1200×630 share card for the home page |

## License

The code is licensed under the [GNU Affero General Public License v3.0](LICENSE). Contributions need
the [Contributor License Agreement](CLA.md); see [CONTRIBUTING.md](CONTRIBUTING.md).

The kukijar name and logo are not covered by the code license; see [TRADEMARKS.md](TRADEMARKS.md).
