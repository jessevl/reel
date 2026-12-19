# API

Every `/v1` route needs `Authorization: Bearer <token>` from PocketBase's `POST /api/collections/users/auth-with-password`. Errors are `{"error_message": "..."}` with a sentence that can be shown as is; `409` means an outside service is not set up (the sentence says where). Admin-only routes answer `403` for others. The handlers are the reference for exact shapes; `frontend/src/api/types.ts` mirrors them.

## Public

| Route | |
| --- | --- |
| `GET /health` | status, version, which services are set up, whether jobs run, library counts |
| `GET /api/claim/{secret}`, `POST /api/claim/{secret}/accept`, `POST /api/setup/claim` | Yard's setup claim. `GET` adds `managed` (true under Yard). Under Yard the accept sets no password: the body may be empty, a `password` in it is ignored, and the owner gets the session (`{username, token}`). Standalone, a password (8 to 72) is required |
| `GET /api/suite/info` | `{"managed":false}` or `{"managed":true,"yardUrl","clientId":"reel","public"}`: whether Yard manages Reel. `public` is `true`, and `yardUrl` is Yard's public sign-in address, when the request's Host is one of the public origins Yard pushed with `PUT /api/suite/config`; otherwise `false` and the home Yard address |
| `GET /api/suite/config`, `PUT /api/suite/config` | managed only (`404` otherwise), `Authorization: Suite <push key>` (`401` without): the gate's public names. `PUT {"publicOrigins":["https://reel.example.net"],"signinUrl":"https://signin.example.net"}`: `https` origins without a path (at most 16), `signinUrl` an `https` origin or `""`; `[]` and `""` clear it; `204`, `400` for bad input. `GET` returns what is stored. Kept in `_params` (key `suite_gate`). Optional `homeNets` (Yard detects the box's on-link global IPv6 prefixes): at most 16 masked IPv6 prefixes in `2000::/3`, `/48` to `/64` (`400` otherwise; omitted means none; `GET` returns it). Managed only, an address inside one of them counts as home for the superuser and `/_/` rule, held in memory (updated on `PUT`, loaded at start). A public Host stays `404`. Host matching: lowercased, a trailing dot and `:443` dropped, `X-Forwarded-Host` only from a loopback peer. On a public Host `/_/` and every superuser token or sign-in answer `404` for every client address, and the sign-in page goes to Continue with Yard once per tab |
| `POST /api/suite/signin` | managed only (`404` otherwise): body `{idToken, nonce}`, Yard's id token; `200` with the session answer of password sign-in (`token`, `record`), `400` malformed, `401` any failed check (Frameer's `suitetoken`: alg other than HS256, signature, `iss`, `aud`, `exp` past or more than 10 minutes ahead, `iat` missing, not before `exp` or more than 5 minutes ahead, `sub` not 1 to 64 of `[A-Za-z0-9_-]`, nonce, replayed `jti`), `403` disabled. Counts toward the failed sign-in budget like password sign-in. |
| `GET /api/suite/apps` | signed-in only: the other suite apps Yard installed, `{"apps":[{"id","name","url"}]}`, from `REEL_SUITE_APPS` ("Name=https://address" pairs, comma-separated; malformed pairs and non-http(s) addresses are skipped); `{"apps":[]}` when unset, so no app switcher |
| `GET /images/{size}/{file}` | a TMDB picture, cached (`w92`…`w1280`, `original`) |
| `GET /stream/file/{token}/{fileId}/{name}` | the file, with ranges and open CORS (token subject `file:<id>`) |
| `GET /stream/hls/{token}/{sessionId}/{name}` | a remux session's `index.m3u8`, `init.mp4`, `seg_NNNNN.m4s` |
| `GET /stream/sub/{token}/{fileId}/{track}.vtt[?offset=s]` | a subtitle track as WebVTT (`s<n>` sidecar, `e<stream>` embedded, `p<key>` a preview from the chooser) |

## People and settings

| Route | |
| --- | --- |
| `GET /v1/me`, `PATCH /v1/me` | the person and their player preferences |
| `PUT /v1/me/password` | answers a fresh `token` |
| `GET/POST /v1/people`, `PATCH/DELETE /v1/people/{id}` | admin: the household's accounts |
| `GET /v1/settings`, `PUT /v1/settings`, `GET/PUT /v1/settings/{key}` | nested read; flat write (`"user.<key>"` writes the person's own scope; system keys need admin); secrets read as `••••••••` |
| `POST /v1/services/{tmdb\|opensubtitles\|trakt\|omdb}/test`, `POST /v1/services/sabnzbd/test` | admin: does the key work (the OMDb test spends one call) |
| `GET /v1/storage` | picture cache and database size |

## Library

| Route | |
| --- | --- |
| `GET /v1/titles?kind&q&filter&sort&limit&offset` | cards; filter `following`, `unfollowed`, `missing`, `active`, `needs_match`, `available`; sort `title`, `added`, `year`, `rating`, `next` |
| `POST /v1/titles` `{kind, tmdb_id, following, profile_id, seasons}` | add (and search when followed); answers the title page |
| `GET /v1/titles/tmdb/{kind}/{tmdbId}` | the title page of the library title with this TMDB number; 404 when it is not in the library |
| `GET/PATCH/DELETE /v1/titles/{id}` | the title page (seasons, episodes with states, files, grabs, the person's progress); follow, profile; remove (`?files=true` moves the files aside) |
| `POST /v1/titles/{id}/refresh`, `/match {tmdb_id}`, `/rescan`; `PUT /v1/titles/{id}/following {seasons, episodes}` | |
| `DELETE /v1/files/{id}` | move a file aside |
| `GET/POST /v1/library/scan`, `GET /v1/library/stats` | |
| `GET /v1/calendar?from&to&all` | episodes and film releases (each with the title's `tmdb_id`) |
| `GET /v1/history?limit&title_id&before` | the Activity feed |
| `GET /v1/never-add`, `DELETE /v1/never-add/{id}` | the never-add list (`{never_add: [{id, kind, tmdb_id, title, year, reason, added_at}]}`): titles removed from the library that a list's sync skips. Removing a title puts it on; adding it by hand takes it off. Everyone. |

## Downloads

| Route | |
| --- | --- |
| `GET /v1/indexers`; admin: `POST /v1/indexers`, `POST /v1/indexers/test`, `PATCH/DELETE /v1/indexers/{id}`, `POST /v1/indexers/{id}/test` | |
| `GET /v1/profiles`, `GET /v1/qualities`; admin: `POST /v1/profiles`, `PATCH/DELETE /v1/profiles/{id}` | A profile's `codec` is `"efficient"` (prefer H.265 or AV1 among releases of the same quality; the default) or `"any"`. |
| `POST /v1/search {title_id, episode_ids, season}` | search in the background |
| `GET /v1/releases?title_id&episode_ids&season` | every release with its decision and a `key`: `accepted`, `held` (no size or posting date yet: not grabbed on its own, decided again at the next RSS sync or search; `POST /v1/releases/grab` still takes it), and the `reason` sentence |
| `POST /v1/releases/grab {key}` | grab one |
| `GET /v1/activity` | downloads in flight, needs you, recent, SABnzbd, failing indexers, `problems_open` (open and replacing problems). Each grab has `stalled_since` (when its progress last rose, once that is 6 hours ago; else `""`) and `needs_space` (finished, waiting for free space; listed under `needs_you` with the sentence in `error`) |
| `GET /v1/downloads/leftovers` | admin only. `{leftovers: [...]}`: downloads whose files Reel could not place (`kind: "grab"`, with `grab_id`, `title_id`, `title`, `poster`, `release_name`, `episodes`, `files: [{path, reason, size}]`) and stray entries of SABnzbd's complete folder (and Reel's category folders in it) that no grab's storage claims and that were last changed over an hour ago (`kind: "stray"`); each has `path`, `name`, `size`, `has_video`, `at`. Without SABnzbd set up only the grabs' leftovers are listed |
| `POST /v1/downloads/leftovers/delete` | admin only. Body `{grab_id}` or `{path}`; deletes the files at once and answers `{deleted, freed_bytes}`. A path must be strictly inside SABnzbd's complete folder (symlinks resolved), not the folder or a category folder itself, not in or around a library root, and not owned by a grab; otherwise 400 with a sentence. A grab's SABnzbd history entry is removed too, and a logbook line (Downloads) says what was deleted |
| `GET /v1/downloads/stats` | admin only. The numbers behind Settings › Downloads and Indexers over the last 14 UTC days, oldest first, days without any as zeros: `{days: [{day, finished, failed, bytes}], indexers: [{id, name, days: [{day, api, grabs}]}]}`. `finished` and `bytes` count imported grabs by the day they finished, `failed` failed ones; an indexer's days come from `indexer_usage`, the counts its daily limits use |
| `DELETE /v1/grabs/{id}?blocklist`, `POST /v1/grabs/{id}/retry`, `POST /v1/grabs/{id}/dismiss` | `blocklist=true` is "Remove and find another" (also "Try another release now" on a stalled download); retry on a download waiting for space tries the import again |
| `POST /v1/grabs/{id}/keep-waiting` | restarts a stalled download's clock (another 24 hours before Reel gives up on it); 204 |
| `GET /v1/blocklist`, `DELETE /v1/blocklist/{id}` | |

## Playback

| Route | |
| --- | --- |
| `POST /v1/play/{fileId}` `{caps, audio_lang, audio_stream, start, episode_id}` | the plan: `method` (`direct`, `remux`, `unplayable`), `audio_convert` (true: a `remux` whose selected audio is re-encoded to AAC while the picture is copied; `caps.Audio` lacking the track's codec triggers it when `aac` is listed), signed `url`, `session_id`, `start_at` (media time of the stream's 0: the keyframe at or before the requested start, found with ffprobe, because the picture is copied; subtitles are shifted by it), tracks (`audio[].playable` is true for a track that is copied or converted), `resume`, `next`, `download` |
| `POST /v1/play/sessions/{id}/ping`, `DELETE /v1/play/sessions/{id}` | keep a remux session alive, end it |
| `PUT /v1/progress` `{title_id, episode_id, position, duration, device, session_id}` | answers `finished` |
| `POST /v1/progress/watched` `{title_id, episode_ids, season, up_to, watched}` | |
| `GET /v1/tonight` | continue, next up, arriving, new, upcoming |
| `GET /v1/tv/devices` | the paired TVs, each with `now` when Reel plays on it |
| `POST /v1/tv/devices/{id}/play` `{file_id, episode_id, start, audio_stream, subtitle}` | play on the TV; answers what it plays (`state`, `position`, `duration`, `item`, `next`, `subtitles`, `audio`, …) |
| `GET /v1/tv/devices/{id}/now` | the same, as the TV goes: `loading`, `playing`, `paused`, `stopped`, `ended`, `failed` (with `error`) |
| `POST /v1/tv/devices/{id}/control` `{action, position, subtitle, audio_stream}` | `pause`, `resume`, `seek`, `stop`, `subtitle`, `audio` |
| `GET /v1/tv/find` (admin) | AirPlay TVs on the network, `paired` or not |
| `POST /v1/tv/pair` `{address, name, model, device_id}` (admin) | the TV shows its code; answers `pairing_id` |
| `POST /v1/tv/pair/{pairingId}` `{code}` (admin) | finish; a wrong code ends the pairing (422) |
| `DELETE /v1/tv/devices/{id}` (admin) | forget a TV |
| `POST /v1/files/{id}/subtitles/search` | fetch missing subtitles now; answers `added` |

## Subtitles

| Route | |
| --- | --- |
| `GET /v1/subtitles/missing?filter=missing\|below\|problems` | groups (film, or series season and state): `title`, `episodes` ("S1 E1–E6"), `file_id` and `lang` for Choose…, `langs` [{lang, state: missing\|below\|ok}], `last_searched`, `next_search`, `reason`; `counts`, `total`, `next_search`, `searching`, `pass_marks` |
| `GET /v1/subtitles/sites` | each site: `enabled`, `state` (`off`, `no_key`, `key_set`, `key_refused`, `no_key_needed`, `not_answering`, `limit`) |
| `POST /v1/subtitles/search` `{file_id?}` | without a file: every file with a language missing or below the pass mark, in the background (`started`, `files`); with one: now (`added`, `replaced`, `rows`) |
| `GET /v1/files/{id}/subtitles/candidates?lang=` | every candidate scored: `site`, `site_name`, `id`, `release`, `score`, `pass`, `refused`, `reason`, `tags`; `pass_mark`, `sites`, `problems`, `current` |
| `POST /v1/files/{id}/subtitles/use` `{site, id, lang}` | save that subtitle beside the file (any score); Reel never replaces it |
| `GET /v1/files/{id}/subtitles/preview?site&id&lang` | the candidate as a signed track for the player |
| `POST /v1/files/{id}/subtitles/{sub}/timing` `{offset_ms, fps_from, fps_to, scope: "everyone"}` | a fixed copy of sidecar `s<n>` (SRT, WebVTT, ASS) under its own name; the original goes to the replaced folder. A subtitle inside the file answers 400. "Only while I watch now" never reaches the server. |

## Problems

Anyone in the household may report and act on any problem.

| Route | |
| --- | --- |
| `POST /v1/problems` `{title_id, episode_id, file_id, kind, detail, note, source, action, context}` | report; `kind` picture, sound, subtitles, playback, other; `detail` per kind (blocky, wrong_shape; wrong_language, out_of_sync, no_sound, too_quiet; missing, wrong, off; stops, wont_start); `action` replace (turn the release down at once), tell, subtitles; the file defaults to the episode's or the film's; `409` when the same kind is open for the file |
| `GET /v1/problems?state=open\|fixed&title_id` | open (newest first) or fixed in the last 30 days, with the title, episode, reporter, label, facts and the replacement download; `open` and `fixed` counts |
| `PATCH /v1/problems/{id}` `{state: fixed\|open}` | mark fixed, or reopen a fixed one |
| `POST /v1/problems/{id}/replace` | blocklist the file's release and search for another; the file stays until the new one is imported, which closes the problem |
| `GET /v1/problems/facts/{fileId}` | the file's audio languages against the release name's claim, with a sentence for the form |

## Discover

| Route | |
| --- | --- |
| `GET /v1/discover?kind` | shelves; `type` is absent for posters, `collections` (with `collections`: id, name, parts, have) or `decades` (with `decades`: year, label, backdrop). Items may carry `when` and `note` (Returning soon) or `who` (Popular in your household) |
| `GET /v1/discover/list/{name}?kind&page` | `trending`, `popular`, `top_rated`, `upcoming`, `on_the_air`, `genre-<id>`, `provider-<id>`, `decade-<year>` (the best rated of a decade) |
| `GET /v1/discover/search?q[&page]` | `library` (page 1 only), `results` (TMDB films and series), `people` (up to 5: id, name, department, picture) and `more` (TMDB has a next page) |
| `GET /v1/discover/title/{kind}/{tmdbId}` | TMDB's details of any title: facts, `imdb_id`, `videos` (YouTube trailers, teasers, clips, featurettes), the whole `cast`, `crew` with ids, `collection`, similar titles, where it streams, its library state |
| `GET /v1/discover/person/{id}` | a person: details, `credits` (one per title with roles, departments and library state), `known_for_titles`, `often_with` |
| `GET /v1/ratings/{imdbId}[?cached=1]` | OMDb's scores (`imdb_rating`, `imdb_votes`, `rotten_tomatoes`, `metacritic`); `set_up` false without a key; `cached=1` never calls OMDb |
| `GET /v1/discover/providers`, `/genres?kind`, `/where?ids=series:1,film:2` | |
| `POST /v1/discover/dismiss`, `DELETE /v1/discover/dismiss/{kind}/{tmdbId}` | |
| `GET/POST /v1/watchlist`, `DELETE /v1/watchlist/{kind}/{tmdbId}` | |
| `GET/POST /v1/lists`, `GET/PATCH/DELETE /v1/lists/{id}`, `POST /v1/lists/{id}/sync` | |

## Import files (admin)

| Route | |
| --- | --- |
| `POST /v1/import-files/scan {path}` | 202 with the job `{id, kind: "scan", running, done, total, ...}`; 400 when the folder is missing, unreadable or inside the library |
| `GET /v1/import-files/scan/{id}` | the job; once `running` is false: `items` (path, name, folder, size, kind, parsed, quality, media, subtitles, `status` matched/unsure/not_matched/already_here, why, match, season, episodes, episode_name, up to 3 `candidates`, existing), `counts`, `videos`, `subtitle_files`, `seconds`, `truncated` (over 5000 videos) |
| `POST /v1/import-files/adopt {items: [{path, title_id \| kind+tmdb_id, season, episode, replace}], mode: "link" \| "move"}` | 202 with the job; titles not in the library are added unfollowed; a file whose title or episode has one already is skipped unless `replace` |
| `GET /v1/import-files/adopt/{id}` | the job with `results` (path, status imported/skipped/failed, message, title_id, title, dest, how linked/copied/moved, replaced) and `counts` |
| `GET /v1/import-files/last` | `{scan, adopt}` (each a job or null): the last finished scan (files gone from disk dropped) and the last adoption if it came after that scan; kept across restarts. `GET .../scan/{id}` and `.../adopt/{id}` also answer from the stored jobs |
| `GET /v1/import-files/dirs?path=` | `{path, parent, library, dirs: [{name, path, library}], places: [{label, path}]}`; without a path it starts at the first place (SABnzbd's downloads folder, then the folders the library roots sit in) |
| `GET /v1/import-files/search?kind=series\|film&q=` | `{candidates}`: library titles first, then TMDB |

## Health, logs and jobs (admin)

| Route | |
| --- | --- |
| `GET /v1/health/checks` | `{summary: {state, needs_you, title, sentence, checked_at, every_minutes, first}, groups: [{name, rows: [{id, group, name, state, sentence, right, fix, fix_label, short, pending, since}]}]}` from the last run; `fix` is a Settings section id or an app route |
| `POST /v1/health/checks/run` | Check now: runs every check, answers the same |
| `GET /v1/logs?level&area&q&before&after&limit` | `{entries: [{id, time, level, area, message, details}], more, today, kept_days, areas}`, newest first; `level` `warn` is warnings and errors; `before`/`after` take an entry's id (Live polls with `after`) |
| `GET /v1/logs/download?day=YYYY-MM-DD` | a day as plain text (today by default) |
| `GET /v1/jobs` | `{jobs: [{id, name, description, every, every_label, choices, fixed, running, progress, last: {started_at, duration_ms, summary, failed}, next_at, late}], running}` |
| `POST /v1/jobs/{id}/run` | Run now (`202`; `409` while it runs) |
| `PATCH /v1/jobs/{id}` `{every}` | one of the job's choices; anything else is `400` |

## Suite accounts (managed by Yard)

Reel's side of Yard's contract (`docs/api/suite-accounts.md` in the Yard repository). Both `REEL_YARD_URL` (no trailing slash) and `REEL_SUITE_SECRET` (64 hex characters) set means managed; one alone, or a bad secret, logs one line and stays standalone. The push key (HMAC-SHA256 of `yard-suite-push-v1`, hex) and the sign-in key (`yard-suite-signin-v1`, raw) derive from the secret. Yard calls these from the host (its proxy refuses them on public names) with `Authorization: Suite <push key>` (`401` without it, `404` standalone; they unbind PocketBase's reject-unknown-token check on these routes only):

| Route | Answers |
| --- | --- |
| `GET /api/suite/roles` | `{roles:{admin, member}}`: admin "Settings: services, indexers, downloads, library and TVs", member "Watches, adds and follows titles; own history and watchlist" |
| `GET /api/suite/people` | `{people:[{sub,name,email,role,enabled}]}`; accounts not linked to Yard have `sub: null` |
| `PUT /api/suite/people/{sub}` | Upsert by `users.yardSub`. `role: owner` with no account for the sub links the existing owner (Yard's name and e-mail win); any other role creates an account with a random password nobody knows. `admin` is `users.admin`. `enabled:false` sets `users.disabled`, ends sessions (the token key changes), refuses `/v1` and stops the person's signed stream links and TV playback; the owner is never disabled. `400` bad input, `409` e-mail in use (`data.email`) or a second owner. A pushed member never becomes the owner by being first. |
| `GET /api/suite/dbadmin` | `{enabled, email}`: whether the database admin (the PocketBase superuser) exists |
| `PUT /api/suite/dbadmin` | `{password}` (8 characters to 71 bytes): creates the superuser `dbadmin@reel.yard.local` or sets its password and ends its sessions; `200 {email}`, `400` for a bad password. Under Yard the superuser does not mirror the owner and does not exist until Yard switches it on; it stays home and Tailscale only. `REEL_RESET_ADMIN_PASSWORD` sets its password. While Yard is down nobody can start a new session; recovery is from the host |
| `DELETE /api/suite/dbadmin` | Removes the superuser; `204`, also when there is none |
| `DELETE /api/suite/people/{sub}?data=keep\|delete` | `204`; `409` for the owner; `204` for an unknown sub; `400` for another `data`. Both values do the same: the shared library stays, the person's own rows go. |

In managed mode `POST /v1/people`, `PATCH` and `DELETE /v1/people/{id}` and `PATCH /v1/me` with a name answer `403` ("People are managed in Yard"); password sign-in and `PUT /v1/me/password` answer `403` "Sign in with Yard." for everyone, the owner included. Stream, subtitle and HLS links made for a person carry their tag (`stream.TagFor`); `play.Service.Revoke` refuses a tag.
