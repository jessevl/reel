# Configuration

Environment variables of the Reel process. Everything else is a setting in the app.

| Variable | Effect |
| --- | --- |
| `SECRET_KEY` | Required. Seals the keys Reel stores. Keep it: without it the stored keys cannot be read. |
| `REEL_ADMIN_EMAIL`, `REEL_ADMIN_PASSWORD` | Create the owner when the database is empty. |
| `REEL_RESET_ADMIN_PASSWORD`, `REEL_RESET_ADMIN_EMAIL` | Set a password at start, the owner's when no e-mail is given. Remove them afterwards. |
| `REEL_PUBLIC_URL` | The address people use, without a trailing slash. |
| `REEL_TRUSTED_PROXY_HEADERS` | The header with the client address behind a reverse proxy, such as `X-Forwarded-For`. |
| `REEL_ALLOW_ADMIN_UI` | `true` serves PocketBase's dashboard at `/_/`. Off by default. |
| `REEL_SABNZBD_URL`, `REEL_SABNZBD_API_KEY` | Fill in SABnzbd's address and key. Yard sets them. |
| `REEL_SETUP_TOKEN`, `REEL_YARD_URL`, `REEL_SUITE_SECRET`, `REEL_SUITE_APPS` | Set by Yard. |

In the Docker image, `/config` holds Reel's data and `/data` is the media folder, with `usenet/` for SABnzbd and `media/tv` and `media/movies` for the library.

## Security

- **The database admin is home-only.** PocketBase's superuser (its sign-in, any request carrying a superuser token, and the dashboard `/_/`, which also needs `REEL_ALLOW_ADMIN_UI=true`) answers only loopback, private, link-local and Tailscale (100.64.0.0/10) addresses, with 403 "The database admin is only available from your home network." Normal accounts work from anywhere. From outside, use an SSH tunnel to the box.
- **Behind your own reverse proxy, set `REEL_TRUSTED_PROXY_HEADERS`** (for example `X-Forwarded-For`), or every client looks like the proxy and counts as local. Under Yard this is set for you. Do not use tunnels or funnels that make internet traffic arrive from a local address.
- **Under Yard the database admin is separate.** With Yard managing Reel, nobody signs in with a password (the owner included) and the PocketBase superuser is not the owner: it does not exist until the owner switches "Database admin" on in Yard, which creates `dbadmin@reel.yard.local` with a password Yard shows once. `REEL_RESET_ADMIN_PASSWORD` sets that password from the host. If Yard is down nobody can start a new session.
- **First owner.** Without `REEL_SETUP_TOKEN` nobody can create an account over the network: the first owner comes from `REEL_ADMIN_EMAIL` and `REEL_ADMIN_PASSWORD`, which only you set.
- Pages carry a Content-Security-Policy: scripts only from Reel itself and Google's Cast SDK.
