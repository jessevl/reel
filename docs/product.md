# What Reel does

Reel is a household's app for films and series. It finds titles, follows them, downloads them from Usenet, keeps the files in standard folders and plays them. How it is built is in [architecture.md](architecture.md).

## People

- One account per person. Everyone can find, add, follow, remove and play titles. Only admins see the server's settings.
- Progress, Continue watching, the watchlist and "Not interested" are per person. The library is shared.
- Each person chooses an audio language, a subtitle language, when subtitles show, and whether the next episode starts by itself.
- With Yard, people sign in with their Yard account. Names, e-mail addresses and roles come from Yard and are read-only in Reel.

## Tonight

The home screen. It opens with the one thing to watch next and a large Resume or Play button. Below it are Continue watching, Next up, New in your library, Arriving (downloads and wanted titles) and Coming this week. A new install shows what to set up first.

## Discover

- Shelves: recommendations with the reason, returning series, collections you have a part of, what others in the household watch, hidden gems, decades, trending, popular, coming soon and top rated.
- Every poster shows its state: available, wanted, downloading, coming, or on one of your streaming services.
- Quick actions on a poster: Add and follow, Watchlist, Not interested.
- Trailers play only when you press Trailer, through YouTube's privacy-enhanced player.
- Lists from Trakt or TMDB can be followed. A list can add its new titles by itself. Titles you removed go on the never-add list, so a list does not bring them back.

**Search** opens over any page with Ctrl K, Cmd K or `/`. It finds titles in the library and on TMDB, people, and settings.

## Titles

Every film and series has one page, whether it is in the library or not.

- It shows the facts, cast and crew, trailers, similar titles, where it streams, and ratings. TMDB's rating is always there; IMDb, Rotten Tomatoes and Metacritic need an OMDb key.
- **Follow** a series for all episodes, only new ones, or from the latest season. Reel downloads what is followed and missing.
- **Quality profile:** which qualities are wanted, when to stop upgrading, the preferred video codec, audio languages, and required, blocked and preferred words.
- **Choose release** lists every release the indexers have, with quality, size, age and the reason it was taken or skipped.
- A person's page shows their work by decade and what you have of it.

The **Series** and **Films** pages show the library with filters, sorting and a title filter. The **Calendar** shows coming episodes and films as an agenda, a week or a month.

## Activity

- **Downloads:** what is on its way, what needs a person, and what finished.
- A download without progress for 6 hours shows as stalled. After 24 hours Reel removes it and tries another release.
- A finished download waits when the import would leave too little free space on the library's disk.
- Reel skips releases that look fake or unsafe: with a password, with a program inside, posted long before the episode aired, or far too small.
- **Left in downloads** (admins) lists files Reel could not place. Match them by hand, try the import again, or delete them.
- **Subtitles** lists films and seasons that lack a language the household wants.
- **Problems** lists what people reported, and closes a report when its file is replaced.
- **History** and the **blocklist** complete the picture.

## Playback

- Reel picks how a file plays on each device: as it is, or repackaged as HLS. The picture is never re-encoded. Audio the device cannot play, such as DTS or TrueHD, is converted to AAC.
- The player has resume, chapters, subtitles, audio tracks, speed, picture in picture, keyboard shortcuts and the next episode.
- A file the device cannot decode can be opened in VLC or Infuse, or cast.
- **Chromecast:** the phone or browser becomes the remote control. Casting has not been tried on real devices (see [known-issues.md](known-issues.md)).
- **AirPlay:** Safari's own button sends the film to a TV.
- **Play on TV:** Reel's server drives a paired Apple TV itself, from any browser. Playback goes on when the phone locks. A bar on every page controls it.
- **Report a problem** with the picture, sound, subtitles or playback. Reel can turn the release down and find another, fix the subtitles, or only tell the household. The file stays until the new one is imported.

## Subtitles

- Reel looks for subtitles in the household's languages on OpenSubtitles (with an account), Podnapisi and Gestdown.
- Each candidate gets a score out of 100 and a reason. The best one above the pass mark is taken, and replaced when a clearly better one appears in the first days.
- The subtitle chooser shows every candidate, with a preview. A subtitle a person chose is never replaced.
- Subtitle timing can be moved while watching, for yourself or saved for everyone.

## Library

- Files get folder and file names that Jellyfin, Kodi, Plex and Infuse read, with `.nfo` files and subtitles beside the video.
- Downloads are hardlinked into the library, so they take no extra space on the same disk.
- Replaced and deleted files move to a `.reel-replaced` folder and are removed after some days.
- Scanning an existing library adds the titles without following them, so a scan never starts downloads.
- **Import files** (admins) reads a folder outside the library, matches each video, and links, copies or moves the ones you choose.

## Settings

| Group | Pages |
| --- | --- |
| You | Account, Playback |
| Household | People, TVs, Discover |
| Library | Library, Subtitles, Import files |
| Downloads | Downloads (SABnzbd), Indexers, Quality |
| Reel | Services (TMDB, OMDb, Trakt), Health, Logs and schedules, About |

- **Health** checks the library folders, free space, SABnzbd, the indexers, TMDB, OpenSubtitles, the background jobs and the database. Each problem links to the place to fix it.
- **Logs** tell in plain sentences what Reel did, for 14 days. Keys and passwords are never logged.
- **Schedules** shows each background job, its last and next run, and Run now.

## Outside services

| Service | For | Needed |
| --- | --- | --- |
| TMDB | Titles, pictures, where it streams | yes, a free key |
| SABnzbd and a Newznab indexer | Downloads | to download |
| OpenSubtitles | Subtitles | no |
| Podnapisi, Gestdown | Subtitles, no key | no |
| OMDb | IMDb, Rotten Tomatoes and Metacritic scores | no |
| Trakt | Public lists | no |

This product uses the TMDB API but is not endorsed or certified by TMDB. The app shows the same notice in Settings › About.
