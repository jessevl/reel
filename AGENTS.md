# Rules for contributors and coding agents

These rules apply to people and to coding agents alike. [CONTRIBUTING.md](CONTRIBUTING.md) has the setup and the pull request steps.

## Project

Reel is a self-hosted app for a household's films and series. It finds titles, follows them, downloads them from Usenet through SABnzbd and Newznab indexers, keeps the library in standard folders, and plays it in the browser, on phones and on TVs. License: AGPL-3.0-only.

| Path | What is there |
| --- | --- |
| `backend/` | Go and PocketBase: the `/v1` API, signed media under `/stream`, pictures under `/images`, the built app |
| `backend/migrations/` | Database migrations |
| `frontend/` | The app: React 19, TypeScript, TanStack Router, Zustand |
| `frontend/src/frameer/` | [Frameer](https://github.com/jessevl/frameer), the shared UI kit and Go kit (a git submodule) |
| `deploy/yard.yml` | The description Yard installs Reel from |
| `docs/` | The documentation ([index](docs/README.md)) |
| `scripts/` | The container entrypoint and sample content for development |

## Where to look

1. [docs/architecture.md](docs/architecture.md): packages, data, the download path, playback, jobs, and why they work this way.
2. [docs/product.md](docs/product.md): what each part does.
3. [docs/api/README.md](docs/api/README.md): the endpoints.
4. [docs/design/README.md](docs/design/README.md): the interface rules.
5. [docs/known-issues.md](docs/known-issues.md), [docs/limitations.md](docs/limitations.md), [docs/roadmap.md](docs/roadmap.md).

When a document and the code disagree, the code is the truth for what exists. Fix the document.

## Commands

| Command | What it does |
| --- | --- |
| `make backend-dev` | The Go server on :3014 in development mode (account `admin@reel.local` / `changeme`) |
| `make dev` | The app on :3004, with a proxy to :3014 |
| `make check` | Everything that must pass: gofmt, go vet, unused Go code, go test, typecheck, ESLint, knip, unit tests and the build |
| `cd backend && go test ./internal/server/ -run TestAdd` | One path end to end, against stub TMDB, Newznab and SABnzbd servers |
| `make image` | The Docker image |

## Rules

- **Never re-encode video.** Playback is direct, or a remux with the picture copied (`-c:v copy`). Only audio may be converted to AAC, and only when the device cannot play it.
- **The library stays standard on disk:** Jellyfin and Kodi names with `[tmdbid-N]`, `.nfo` files, subtitles beside the video (`internal/naming`).
- **Nothing in the library is deleted outright.** Replaced and deleted files go to `<root>/.reel-replaced/<date>/`.
- **Secrets** are sealed (`config.Secrets`), never returned by the API and never logged. Newznab links carry keys, so errors pass through `newznab.Redact`.
- **Outside services** are reached only through their clients, from `internal/outside`. A service that is not set up answers `outside.ErrNotSetUp`, with a sentence that says where to set it up.
- **Stream URLs** carry a signed token in the path (`stream.Signer`). Never accept a file id on `/stream` without its token.
- **SQL** uses bound parameters only. Migrations are append-only; never edit one that has been released.
- **Rows that belong to a person** (progress, watchlist, dismissed) are scoped by `e.Auth.Id`. The library is shared. Being an admin only opens the server's settings.
- **The TMDB notice** in Settings, About stays visible. TMDB's terms require it.

### TypeScript

- Strict TypeScript, no `any`. Call the API only through `src/api/reel.ts`.
- Use the tokens from Frameer and `styles/reel.css`. No new hex colors in components. Coral marks actions, progress and the current item.
- Do not import Lucide in app code; use Frameer's line icons.
- Never edit `src/frameer` here. Change it in the Frameer repository and update the submodule.
- Interface text is plain and in sentence case. Errors say what went wrong and where to fix it.

### Go

- Code passes `gofmt` and `go vet`. Wrap errors with context.
- Tests sit next to the code and use no network: `httptest` servers and recorded replies.

## Comments and docs

- Every file starts with a header: `@file`, `@description` and `Used by`.
- Comments say why, in the present tense. Delete a comment that repeats the code.
- Keep the notice in files adapted from another project.
- No decision numbers, dates or history in code or docs. History is in git.
- Examples use neutral names and domains such as `example.com`. Never put a real key, address or person in a fixture.
- Write plain English in short sentences. Change the docs in the same change as the code.

## Tests

New behavior has tests. Never skip, delete or weaken a test to make a change pass.

## Commits

- Branch from `main`: `feat/...`, `fix/...`, `docs/...`.
- Use Conventional Commits with the area as scope: `feat(acquire): ...`, `fix(player): ...`.
- Every commit passes `make check`. Do not commit secrets, `backend/data/`, `node_modules/` or `dist/`.
