# Link Bookmarks (Go)

This project is a single-binary Go web app for saving and managing bookmark links with preview metadata.

It provides:
- URL bookmark CRUD stored in `data/links.json`
- Automatic preview fetch (title + image) from page metadata (`og:title`, `title`, `og:image`, `twitter:image`)
- Duplicate detection using canonicalized URLs
- Reactions (`love` / `like`)
- Sorting, filtering, and pagination
- JSON backup download
- Embedded frontend served directly by the Go server

## Requirements

- Go 1.24+ (or compatible with the `go.mod` setting)

## Run

From the project root:

```bash
go run . -addr 127.0.0.1:8080
```

Then open:

- [http://127.0.0.1:8080](http://127.0.0.1:8080)

## Build

```bash
go build -o links-app .
./links-app -addr 127.0.0.1:8080
```

## Data file location

By default, links are stored at:

- `data/links.json`

You can override this path:

```bash
go run . -data /absolute/path/to/links.json
```

## HTTP endpoints

- `GET /` - Serves the app UI
- `POST /api` - JSON API actions
- `GET /download?backup=1` - Downloads JSON backup (`links-backup-YYYY-MM-DD.json`)

All API requests must send:

- `Content-Type: application/json`

### API actions (`POST /api`)

Send JSON with an `action` key:

- `list`: list links with pagination/sort/filter
- `create`: create link and fetch preview
- `update`: update URL/title/image
- `delete`: delete a link by id
- `refetch`: refresh title/image preview for a link
- `react`: toggle `love` or `like`

## Notes

- The server sets `X-Content-Type-Options: nosniff`.
- Preview fetching depends on target site/network availability.
- If preview fetch fails, link saving still succeeds and returns a preview warning.
