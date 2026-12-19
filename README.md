<p align="center"><img src="frontend/public/icons/app-icon.svg" alt="" width="96" height="96"></p>

<h1 align="center">Reel</h1>

<p align="center"><b>Films and series for the household: find them, fetch them, watch them.</b></p>

<p align="center">
  <a href="https://github.com/jessevl/reel/actions/workflows/check.yml"><img src="https://github.com/jessevl/reel/actions/workflows/check.yml/badge.svg" alt="Checks"></a>
  <a href="https://github.com/jessevl/reel/releases/latest"><img src="https://img.shields.io/github/v/release/jessevl/reel?color=C24F3B" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-6F6A64" alt="License: AGPL-3.0"></a>
  <a href="https://github.com/jessevl/yard"><img src="https://img.shields.io/badge/part%20of-Yard%20suite-E8705F" alt="Part of the Yard suite"></a>
</p>

Reel is one app for what the family watches. Discover what to watch next, follow series, let Reel fetch releases over Usenet through SABnzbd, and play them in the browser or on the TV. Your library stays in standard folders that any player can read.

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/tonight-dark.webp"><img src="docs/screenshots/tonight.webp" alt="Tonight: pick up an episode, continue watching and what is new"></picture>

<a href="https://github.com/jessevl/yard"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/yard-dark.webp"><img src="docs/images/yard.webp" alt="Part of the Yard suite. Reel runs on its own, and is at its best inside Yard: one install, one sign-in for the household, backups, your own domain and updates. Get Yard."></picture></a>

## Highlights

### Tonight

Continue watching per person, what is next, what is on its way, what is new in the library and what airs this week.

### Discover what to watch

Recommendations from what each person watched, with the reason, plus trending, coming soon and genres. Every poster says whether it is in the library, wanted, downloading or on one of your streaming services.

### Follow series, get every episode

Follow a title from the start or only its new episodes, pick a quality, and see each episode's state. Reel searches your indexers, SABnzbd downloads and repairs, and the files land in your library under standard names.

| | |
| --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/title-dark.webp"><img src="docs/screenshots/title.webp" alt="A series with an episode on its way"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/films-dark.webp"><img src="docs/screenshots/films.webp" alt="The film library"></picture> |
| **A series.** What you have, and what is arriving. | **Films.** The library, with each title's state. |

### Play anywhere, including the TV

Films and episodes play in the browser and the installed app without re-encoding the picture, with subtitles, audio tracks and the next episode. Play them on an Apple TV, or cast with AirPlay from your phone. Chromecast is there too, but has not been tried on real devices yet.

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone-dark.webp"><img src="docs/screenshots/phone.webp" alt="Tonight on a phone" width="260"></picture></p>

## Everything else

| | |
| --- | --- |
| **Watchlists** | Per person, plus Trakt or TMDB lists that can add their new titles by themselves. |
| **Downloads** | Newznab indexers with their daily limits, quality profiles with upgrades, and a failed release swapped for the next best. |
| **Subtitles** | Beside the file, inside it, or fetched from OpenSubtitles. |
| **Your library** | Standard folder names, `.nfo` files and sidecar subtitles: Kodi, Jellyfin or Infuse can read the same folders. |

## Install

### With Yard (recommended)

In [Yard](https://github.com/jessevl/yard), open Apps › Pre-built apps and install Reel with SABnzbd. Yard links the two and your media folders.

### On its own, with Docker Compose

[docker-compose.yml](docker-compose.yml) runs Reel and SABnzbd on one media folder:

```sh
curl -fsSLO https://raw.githubusercontent.com/jessevl/reel/main/docker-compose.yml
export SECRET_KEY=$(openssl rand -hex 32) MEDIA_ROOT=/srv/media
export REEL_ADMIN_EMAIL=you@example.com REEL_ADMIN_PASSWORD='a long password'
docker compose up -d
```

Keep `SECRET_KEY`: it seals the stored keys. Open `http://your-server:3014` and add a free [TMDB API key](https://www.themoviedb.org/settings/api), SABnzbd and your indexers in Settings. Both apps must see the media folder at the same path, so that imports are instant hardlinks. [docs/configuration.md](docs/configuration.md) has the settings and notes for use behind a proxy.

## Not supported

- **Torrents.** Reel downloads over Usenet only.

Casting to a Chromecast has not been tried on real devices ([known issues](docs/known-issues.md)). More in [docs/limitations.md](docs/limitations.md).

## Documentation

- [Product](docs/product.md): what each screen does
- [Configuration](docs/configuration.md): settings and security
- [Architecture](docs/architecture.md): searching, importing and playback
- [API](docs/api/README.md): the endpoints

## Contributing

Go and [PocketBase](https://pocketbase.io) on the server, React and TypeScript on [Frameer](https://github.com/jessevl/frameer) in the browser. `make check` runs every check. Read [CONTRIBUTING.md](CONTRIBUTING.md) to get started, or [AGENTS.md](AGENTS.md) if you work with a coding agent.

## License

[AGPL-3.0](LICENSE). Other people's work is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Report security issues privately through GitHub's *Report a vulnerability* ([SECURITY.md](SECURITY.md)).

This product uses the TMDB API but is not endorsed or certified by TMDB.
