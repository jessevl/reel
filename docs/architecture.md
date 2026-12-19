# Architecture

How Reel is built, and why. What it does for people is in [product.md](product.md); the endpoints are in [api/README.md](api/README.md).

## Overview

One Go process (PocketBase plus Reel's packages) serves the `/v1` API, PocketBase's sign-in under `/api`, signed media under `/stream`, TMDB pictures under `/images`, and the built app. Data lives in PocketBase's SQLite database (`DATA_DIR/pb_data`), the picture cache (`DATA_DIR/images`), stream sessions (`DATA_DIR/stream`) and the log (`DATA_DIR/logs`). The library is plain folders on the shared media tree (`/data/media/tv`, `/data/media/movies`), which SABnzbd also writes to (`/data/usenet/...`).

```
Browser / PWA / phone ──JSON, HLS──▶ Reel ──titles, art──▶ TMDB
Chromecast, AirPlay ───signed URLs──▶  │   ──RSS, search──▶ Newznab indexers
                                       │   ──addfile, queue, history──▶ SABnzbd ──writes──▶ /data/usenet/complete
                                       │   ──hardlink, rename, NFO──▶ /data/media/{tv,movies}
                                       └── ──subtitles──▶ OpenSubtitles, Podnapisi, Gestdown;  lists ──▶ Trakt, TMDB;  ratings ──▶ OMDb
```

Reel and SABnzbd must see the media tree at the same path (`/data`), so an import is a hardlink and needs no path mapping.

## Why it works this way

- **SABnzbd does the downloading.** Repairing and unpacking Usenet downloads is solved there. Reel decides what to fetch and where it goes.
- **Video is never re-encoded.** That would need a fast machine per viewer. Copying the picture into HLS costs almost nothing, and converting one audio track costs little.
- **Stream URLs carry a signed token in the path**, because `<video>`, Chromecast and Apple TVs cannot send a sign-in header.
- **The library keeps the names Jellyfin and Kodi use**, so other players can read it and leaving Reel is easy.
- **Nothing in the library is deleted outright.** Replaced and deleted files move to `<root>/.reel-replaced/<date>/` and are purged after `library.keep_replaced_days`.
- **A scan follows nothing.** Following is a person's choice, so scanning an existing library cannot start a wave of downloads.
- **TMDB is the only required metadata source.** It covers films and series with a free key.

## Packages (backend/internal)

| Package | Holds |
| --- | --- |
| `server` | Wiring, middleware, `/health`, the built-in health checks, serving the app. |
| `config`, `accounts`, `setup`, `settings`, `suite`, `people`, `testutil` | Environment, the owner, Yard's setup claim, the settings store, managed mode under Yard, `/v1/me` and accounts, the test harness. Most bind packages of Frameer's Go kit to Reel's values. |
| `store` | Rows as Go values and shared queries. |
| `parse` | Release and file names to title, year, season, episodes, quality, codec, languages and group. |
| `decide` | Quality profiles and the decision on each release: accepted with a score, skipped with one sentence, or held until its size or date is known. Safety rules come before the profile. |
| `newznab`, `sabnzbd`, `tmdb`, `opensubs`, `trakt`, `omdb` | Clients for outside services. Keys never appear in errors. |
| `outside` | Builds those clients from the settings and drops them when a key changes. |
| `subsites`, `subtext`, `subtitles` | Podnapisi and Gestdown; subtitle encodings and timing; which languages a file wants, scoring, searching and the chooser. |
| `library` | Titles, following, metadata, the scan, imports, files, and the views the app shows. |
| `acquire` | Indexers, profiles, searches, the RSS sync, grabs, following SABnzbd, the blocklist, leftovers. |
| `probe`, `naming`, `stream` | ffprobe facts; library names and NFO files; the playback plan, signed URLs, HLS sessions and WebVTT. |
| `play` | Playback routes, subtitle tracks, progress, Tonight. |
| `airplay`, `tv` | An AirPlay 2 sender; paired TVs and what each plays. |
| `discover`, `ratings`, `images` | Shelves, search, people and lists; OMDb scores kept a week; the picture cache. |
| `problems` | Reports of a broken file and their follow-up. |
| `jobs`, `logbook`, `health` | The scheduler, the log for people, and the health checks. |

Frameer's Go kit (`github.com/jessevl/frameer/go`) holds what the suite's apps share: home-network checks, the request-log mask, sealed secrets, managed mode, accounts, settings, rate limits, the setup claim and more. `backend/go.mod` replaces it with the submodule in `frontend/src/frameer/go`, so the interface and the server always use the same Frameer commit.

## Data

Collections are closed: every read and write goes through `/v1`.

| Collection | Holds |
| --- | --- |
| `titles`, `seasons`, `episodes` | Series and films, their facts, what is followed, and where the files are. A title is unique by kind and TMDB number. |
| `files` | A video on disk: path, size, quality, release name, ffprobe facts, subtitles. Several episodes may point at one file. |
| `profiles`, `indexers`, `indexer_usage` | Quality profiles; Newznab indexers with sealed keys; calls and grabs per day. |
| `grabs` | A release sent to SABnzbd, its state, progress, error and leftover files. |
| `blocklist`, `history` | Releases never to take again; the Activity feed. |
| `progress`, `watchlist`, `dismissed` | Per person. |
| `lists`, `never_add` | Followed lists; titles a list must not add again. |
| `problems`, `subtitle_wants`, `ratings` | Reports; wanted subtitles per file; OMDb scores. |
| `settings`, `job_runs`, `hand_jobs` | Settings (secrets sealed); each job's last run; the last imports by hand. |

One function (`library/views.go`) decides the state of an episode or film everywhere: available, importing, downloading, queued, wanted, airs, or skipped.

## The download path

1. **Want.** Aired episodes and released films that are followed and have no file, or a file below the profile's cutoff.
2. **Find.** The RSS sync matches new releases by id, then by title. Searches ask each indexer with the best query it supports. Reel asks for a season pack when at least half of a fully aired season is missing.
3. **Decide.** `decide.Evaluate` judges every release. The best accepted one is grabbed. The ranking is quality, revision, codec preference, preferred words, season pack, indexer priority and age.
4. **Grab.** Reel fetches the NZB, which counts against the indexer's limit, and hands it to SABnzbd.
5. **Follow.** Reel reads SABnzbd's queue and history every 5 seconds while something downloads. A grab counts as gone only after several reads and ten minutes, because SABnzbd may be restarting. After 24 hours without progress the release is blocklisted and the next one is tried.
6. **Import.** Reel checks the free space, maps the videos to episodes, checks their length and hardlinks them under standard names, with subtitles and NFO files. Files it cannot place stay on disk and are listed as leftovers.
7. **Fail.** The reason comes from SABnzbd's message or stage log, as a plain sentence. The release is blocklisted and the search repeated, up to `acquire.max_tries` times a week.

A release that a person turns down is blocklisted by name and by a fingerprint (`decide.Fingerprint`): episodes or film, resolution, source, codec, group and size. Without the fingerprint the same release could return under another name, for example for a file that Reel did not download. While a problem waits for a replacement, its file counts as wanted whatever its quality, and stays on disk until the new one is imported.

## Playback

`POST /v1/play/{file}` gets what the device can decode and returns a plan (`stream.Decide`):

- **direct:** the file plays as it is, with HTTP ranges.
- **remux:** ffmpeg copies the streams into fMP4 HLS segments in `DATA_DIR/stream/<session>`. A session ends 3 minutes after its last request.
- **remux with converted audio:** the picture is copied and one audio track is encoded to AAC, stereo or 5.1. The encoder starts at the same keyframe as the copied picture (`-noaccurate_seek`), so the sound stays in step after a seek.
- **unplayable:** the device cannot decode the video, or plays no AAC.

ffmpeg reads the first 90 seconds at full speed and then at three times real time, without pauses. The steady pace matters: a player that sees an unfinished playlist stand still takes it as the end of the stream.

**TVs.** The server can play on a TV in three ways:

- **Chromecast:** the page gives the receiver a stream URL.
- **AirPlay from Safari:** the page plays the session's master playlist, which lists the text subtitles, and Safari hands that address to the TV.
- **Play on TV** (`internal/tv`): the server commands a paired Apple TV over AirPlay 2. It plans with the TV's abilities, follows the position, saves progress and starts the next episode, so a locked phone does not stop it. tvOS has no seek command for a sender, so a seek restarts the stream at the new place. When a TV reports the end long before the end of the file, Reel treats it as a lost stream and starts again there.

The TV fetches from the address in the browser's bar, or from the setting `tv.reel_address`. Home names are used over plain `http`, because a TV does not trust a private certificate.

URLs are valid for 12 hours. A token carries a short tag of the person, so the links of a disabled person stop at once. Subtitles are served as WebVTT from files beside the video or from text tracks inside it.

## Subtitles

All sites are asked at once for a file's languages. Each candidate is scored (`subtitles/score.go`) on title, year, episode, release group, source, resolution, codec and more. A match on the file's hash is a full score. Another title, year or episode is refused, and so are forced subtitles. The best at or above the pass mark (`subtitles.pass_mark_film`, `subtitles.pass_mark_episode`) is saved beside the video as UTF-8.

## Jobs

`internal/jobs` keeps a registry. Each job has a schedule with a few choices, never overlaps itself, reports progress and returns one line on what it did. A daily job whose hour passed while Reel was off runs once soon after start-up.

| Job | Default |
| --- | --- |
| Follow downloads | every 5 s while something downloads, else every minute |
| Check indexers for new releases | every 15 min |
| Search for what is missing | hourly, a daily number of searches spread over the day |
| Scan the library | nightly |
| Refresh titles from TMDB | every 30 min, titles that are due |
| Read new files | every 2 min |
| Look for subtitles | every 30 min, files that are due |
| Sync lists | nightly |
| Empty the replaced-files folder | daily |
| Tidy playback sessions | every 30 s |
| Health checks | every 5 min |

Packages add jobs with `Scheduler.Add(jobs.Spec{...})` and health checks with `health.Register`. A health problem counts only when two runs in a row see it, so a restart of SABnzbd alarms nobody.

The log (`internal/logbook`) masks keys, tokens, passwords and indexer links before a line is written. Lines go to day files that are kept 14 days.

## Frontend

`frontend/` is a React 19 app with TanStack Router and Zustand. `src/api/reel.ts` is the only place that calls the API. The shell, settings parts and icons come from Frameer (`src/frameer`, a git submodule). The app is installable and caches its shell and pictures.

A title has one address, `/title/{series|film}/{tmdbId}`. The page asks the library and TMDB side by side, so it can show the same page for a title that is not in the library. `/title/{id}` and `/preview/...` redirect to it.

## Security

- **The database admin works only from home.** PocketBase's superuser and its dashboard answer only loopback, private, link-local and Tailscale addresses, judged by the real client address (`REEL_TRUSTED_PROXY_HEADERS` behind a proxy).
- **No open first run.** Without a setup token or `REEL_ADMIN_*`, nobody can create the first account over the network.
- **Secrets are sealed** with a key derived from `SECRET_KEY` and never returned by the API.
- **Pages carry a Content-Security-Policy:** scripts only from Reel and Google's Cast SDK, frames only from YouTube's privacy-enhanced player.

## Under Yard

`deploy/yard.yml` describes the app to Yard: Reel joins the media network, keeps its data in `/config` and mounts the media tree as `/data`. Yard fills in the SABnzbd address and key once, while they are empty.

`REEL_YARD_URL` and `REEL_SUITE_SECRET` together switch on managed mode. People and roles come from Yard, everyone signs in through Yard, and no password works in Reel. The database admin is then a separate account that exists only when Yard switches it on. While Yard is down nobody can start a new session. Removing a person deletes their own rows; the library stays. The contract is in [api/README.md](api/README.md#suite-accounts-managed-by-yard).
