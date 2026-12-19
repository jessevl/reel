# Known issues

- **Chromecast** has not been tried on real devices. Casting is written against Google's documentation and may need fixes.
- **Casting depends on the page.** While casting to a Chromecast, progress is saved only while Reel's page is open and awake. Play on TV does not have this limit.
- **AirPlay needs an address the TV can reach and trust.** A home name with a private certificate does not work; plain `http` at home does.
- **Seeking on an Apple TV restarts the stream**, and so does changing the subtitle or the audio. It takes a second or two.
- **A subtitle chosen for an Apple TV cannot be switched off with the TV's remote.** Switch it off in Reel.
- **Jumping far ahead** in a repackaged file can take a few seconds.
- **Low disk space stops every import**, also imports that need no extra space because they are hardlinks. Free some space or lower the margin in Settings › Library.
- **Dates with the day first** in a release name ("12.11.2024") are not recognized as a daily episode.
- **A loose film file directly in the films folder** is ignored by the scan. Put it in a folder of its own.
- **A wrong OpenSubtitles username or password** shows in Logs under Subtitles, not on the Health page.
