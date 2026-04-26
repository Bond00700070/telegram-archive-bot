# tgsave

A Telegram bot that archives anything you forward to it — photos, videos,
documents, voice notes, animations — to pluggable storage backends:
**local disk**, **S3** (and any S3-compatible service), **WebDAV**, or
**rclone** (which gives you 70+ cloud providers).

It also accepts plain links in chat: send a YouTube URL and it will run
`yt-dlp`; send a magnet link or HTTP URL and it will run `aria2c`. The
final file is uploaded to the storage backend chosen by your config-driven
routing rules.

Written in Go, ships as a small Docker image.

## What this does NOT do

This bot **uses the standard Telegram Bot API**. It does not log in with a
phone number, does not run as a userbot, and does not attempt to bypass
Telegram's "Restrict Saving Content" / `noforwards` flag on channels. If a
channel owner has explicitly opted their content out of redistribution,
this tool respects that.

It will save:

- Anything you send/forward to it directly in DM.
- Anything in groups it's a member of (when forwarded to it).
- Anything in channels where you've added it as an admin (the channel
  owner controls this).

That covers the legitimate "I want a personal archive of stuff I send
through Telegram" use case in full.

## Quick start

### 1. Get a bot token
DM `@BotFather` on Telegram, run `/newbot`, copy the token.

### 2. Get your user ID
DM `@userinfobot` on Telegram, copy the numeric ID.

### 3. Write `config.toml`
Copy `config.example.toml` to `config.toml`, paste in your token and user ID,
and edit the storage / route sections to taste.

### 4. Run

```bash
go build -o tgsave ./cmd/tgsave
./tgsave -config ./config.toml
```

Or with Docker:

```bash
docker compose up -d
```

DM the bot any media or link, and watch it save.

## Configuration

See [`config.example.toml`](./config.example.toml) for a fully-commented
example. The shape is:

```toml
[bot]
token = "..."
allowed_user_ids = [12345]    # required, default-deny

[[storage]]
name = "local"
type = "local"                # local | s3 | webdav | rclone
path = "/data/tgsave"

[[storage]]
name = "s3"
type = "s3"
bucket = "..."
region = "..."
# endpoint = "..."            # for R2 / MinIO / Wasabi etc
# use_path_style = true       # MinIO
access_key_id = "..."
secret_access_key = "..."
prefix = "tgsave/"

[[storage]]
name = "nextcloud"
type = "webdav"
url = "https://cloud.example.com/remote.php/dav/files/alice"
username = "alice"
password = "..."
path = "/Telegram"

[[storage]]
name = "gdrive"
type = "rclone"
remote = "gdrive"
path = "/TelegramArchive"

[[route]]                     # first match wins
match_kind = "youtube"
backend = "gdrive"

[[route]]
match_kind = "video"
match_chat = [-1001234567890]
backend = "s3"

[[route]]
match_kind = "*"              # catch-all
backend = "local"

[downloaders]
ytdlp_path = "yt-dlp"
aria2_path = "aria2c"
work_dir = "/tmp/tgsave"
```

### Recognised route kinds

| Kind          | When it matches                                    |
| ------------- | -------------------------------------------------- |
| `*`           | any                                                |
| `photo`       | still images                                       |
| `video`       | regular videos                                     |
| `video_note`  | round Telegram video notes                         |
| `animation`   | GIFs / silent looping videos                       |
| `audio`       | music files                                        |
| `voice`       | voice notes                                        |
| `document`    | anything sent as a file attachment                 |
| `youtube`     | a YouTube URL in the message text                  |
| `magnet`      | a `magnet:` link in the message text               |
| `http`        | any non-YouTube HTTP/HTTPS URL                     |

### Storage key layout

Files land at:

```
<prefix>/chat-<chat_id>/<YYYY-MM-DD>/<filename or auto-generated>
```

For URL downloads the per-kind subdir (`youtube/`, `magnet/`, `http/`) is
inserted between the date and the filename so the layout stays predictable.

## Architecture

```
cmd/tgsave/                 main; loads config, wires subsystems, runs polling loop
internal/config             TOML schema + validation
internal/auth               user-id allowlist (default-deny)
internal/bot                tgbotapi wrapper, polling dispatcher, Telegram interface
internal/storage            Backend interface + 4 implementations
internal/router             pattern-based route resolver (kind / chat / host)
internal/downloaders        yt-dlp + aria2c wrappers (subprocess, mockable)
internal/pipeline           orchestrator: update -> classify -> download -> store -> ack
```

The pipeline depends on small interfaces (`bot.Telegram`,
`storage.Backend`, `downloaders.CommandRunner`) so end-to-end tests run
without a live bot or any external binaries.

## Testing

```bash
go test ./...
```

Coverage:

- **config**: parse + validate, reject unknown backend types, dup names,
  missing fields, missing allow-list, unknown kinds, undefined backend
  references.
- **auth**: allow / deny / nil-receiver / empty allowlist.
- **router**: kind matching, chat-id list match, host glob, fallthrough,
  first-match-wins.
- **storage/local**: round-trip writes, traversal neutralisation, overwrite.
- **storage/webdav**: round-trip against an `httptest` server, basic-auth
  pass and fail, pre-existing collection handled.
- **storage/s3**: PUT against a stub server (path-style, virtual-hosted
  style), SigV4 header shape with pinned time, prefix joining.
- **storage/rclone**: argv shape and stdin piping with a mock command runner.
- **downloaders**: URL kind detection (YouTube / magnet / HTTP / scheme
  rejection), yt-dlp argv, aria2 argv for both magnet and HTTP.
- **pipeline**: deny non-allowed user, save photo, save document by
  filename, no-route error, chat-id route override, link extraction,
  media classification.

## Security

- The bot has its own dedicated Telegram user; it can only see what's
  shared with it. Keep its token secret.
- `allowed_user_ids` is **required** and acts as a default-deny gate;
  unknown users get a refusal message and nothing is saved.
- For Telegram media, only `api.telegram.org` is contacted; for URLs,
  only the host you send.
- Storage credentials live in `config.toml`; protect that file (e.g.
  `chmod 600`) and / or mount it read-only into the container.

## Limitations

- Files larger than 20 MB cannot be downloaded by Telegram bots — that's
  a Bot API limit, not a tgsave bug. Use Telegram clients with `Premium`
  or a self-hosted Bot API server (`tdlight-telegram-bot-api`) if you
  need larger media. The bot will return Telegram's "file is too big" as
  an error message.
- Streaming is not implemented for S3 — uploads buffer in memory. If
  you're regularly archiving multi-gigabyte files to S3, switch the
  route to `local` (which streams to disk) and rclone-sync separately.
- yt-dlp / aria2c / rclone must be present on `$PATH`. The provided
  Dockerfile bundles all three plus `ffmpeg`.
