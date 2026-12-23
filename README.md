# YRM Transfer

A small self-hosted drop box between your own phone and computer. Send text, links, photos, videos or files from one device and pick it up on the other, now or later. Everything expires on its own unless pinned.

Built for one person on a home network: one account, one Go binary with a Vue page, one container.

## Features

- One timeline for all your devices, new items show up at once
- Copy with one tap, also over plain HTTP
- Pin what should stay, text and links are deleted after 30 days, files after 7
- Files up to 10 GB, sent with the + button, by drag and drop or Ctrl+V; an interrupted upload continues where it stopped
- Install it on the home screen of a phone (needs HTTPS)
- View pictures and play videos in the page, copy a picture straight to the clipboard (needs HTTPS)
- Search, filters, undo after deleting
- Nothing is lost on a bad connection: the text stays in the box, and a retry is never added twice

## Quick start

```bash
mkdir -p /docker/yrm_transfer && cd /docker/yrm_transfer
curl -fsSLO https://raw.githubusercontent.com/yuanruoming/yrm_transfer/main/docker-compose.yml
docker compose up -d
```

Open `http://<host>:10444` and create the account right away: until then, anyone who opens the page can.

| Variable | Default | Purpose |
|---|---|---|
| `TEXT_DAYS` | `30` | Days that text and links are kept |
| `FILE_DAYS` | `7` | Days that photos, videos and files are kept |
| `FRAME_ANCESTORS` | none | Addresses that may show it in a window, such as YRM Docker, separated by spaces |
| `TRUSTED_PROXIES` | this host and its Docker networks | Proxies whose `X-Forwarded-*` headers are trusted; `none` trusts no one |
| `LISTEN_ADDR` | `:10444` | Listen address |
| `DATA_DIR` | `/app/data` | Database and files |

Keep it on your LAN or behind a VPN, not directly on the internet.

## Development

```bash
cd web && npm install && npm run build && cd ..   # the Go code embeds web/dist
go run ./cmd/server                               # http://localhost:10444
cd web && npm run dev                             # page with live reload on :5174
go test ./... && (cd web && npm test)
```

[PLAN.md](PLAN.md) holds the scope and decisions (Chinese), [prototype.html](prototype.html) the mock-up of the interface.
