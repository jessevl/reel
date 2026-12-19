# Contributing

Thank you for helping. Read [AGENTS.md](AGENTS.md) first: it has the layout and the rules, for people and coding agents alike. Security problems go through [SECURITY.md](SECURITY.md), not a public issue. Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## What to work on

Pick an open issue or an entry from [docs/known-issues.md](docs/known-issues.md) or [docs/roadmap.md](docs/roadmap.md). Open an issue first for a new feature, a new dependency or a change to the database. Reports from real Chromecast devices are very welcome.

## Setup

You need Go (the version in `backend/go.mod`; the toolchain downloads itself), Node 22 or newer, and Git with submodules. `ffmpeg` and `ffprobe` are needed to play files, not to run the tests.

```sh
git clone --recurse-submodules https://github.com/jessevl/reel.git
cd reel
(cd frontend && npm ci)
make backend-dev   # the server on :3014
make dev           # the app on :3004, in a second terminal
```

Open <http://localhost:3004> and sign in with `admin@reel.local` and `changeme`.

`python3 scripts/sample-content.py --clip clip.webm` fills the library with sample titles in every state, so you can work without a TMDB key, an indexer or SABnzbd. `--remove` takes them out again.

Do not run `npm ci` inside `frontend/src/frameer`: a second copy of React breaks the app.

## Trying a TV

`go run ./cmd/airplaytest` in `backend/` finds an Apple TV, pairs with it and plays an address, and prints what the TV answers. A Chromecast or Apple TV must be able to reach Reel: use the server's address on your network, not `localhost`.

When casting fails, look in Settings, Logs and schedules, area Playback. Include the device's model and those lines in your report.

## Pull requests

- Keep one change per pull request and say what changed and why.
- Run `make check`. Add screenshots, desktop and phone, for a change to the interface.
- Update the docs the change touches, and remove the known issue it fixes.

A push to `main` runs a quick check. A maintainer makes a release with `[release]`, `[minor]` or `[major]` in a commit's subject, or by hand in GitHub Actions. A nightly run releases what changed since the last one. The release runs every check, raises `VERSION` and publishes the image.

By contributing you agree that your work is licensed under [AGPL-3.0-only](LICENSE).
