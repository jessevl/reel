# Security policy

## Supported versions

Only the latest release receives security fixes. Releases are listed on [GitHub Releases](https://github.com/jessevl/reel/releases); the image is `ghcr.io/jessevl/reel`.

## Reporting a vulnerability

Report it privately through GitHub: open the repository's **Security** tab and choose **Report a vulnerability**. Please do not open a public issue or pull request for a security problem.

Include the version, what you did, what happened and what you expected. A proof of concept helps. Remove API keys and indexer links first.

## What to expect

You get an acknowledgement, then a fix in a new release, and a security advisory on GitHub that credits you if you wish. If a report turns out not to be a vulnerability, you get the reasoning.

## Security model

- **Reel is meant to sit behind a reverse proxy with HTTPS** when it is reachable from outside. Set `REEL_TRUSTED_PROXY_HEADERS` then, or every client looks local.
- **The database admin works only from home.** PocketBase's superuser and its dashboard refuse public addresses. The dashboard also needs `REEL_ALLOW_ADMIN_UI=true`.
- **No open first run.** The first account comes from `REEL_ADMIN_EMAIL` and `REEL_ADMIN_PASSWORD`, or from Yard's one-time link.
- **Everyone in the household can manage the library.** Only admins can read or change the server's settings. Keys are sealed with `SECRET_KEY` and never shown again.
- **Stream links work without signing in**, because TVs cannot sign in. They are signed, name one file and expire after 12 hours. Treat a copied link as access to that file.
- **Keys stay out of logs.** Reel masks API keys, tokens and indexer links before it writes a line.
