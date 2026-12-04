# gtarot-web

A web app that draws a three-card tarot spread and streams a Jungian psychological interpretation via the Gemini API.

Built on [gtarot](https://github.com/usenix17/gtarot). All 78 Rider-Waite card images (500px JPEG) and the web page are embedded in the binary.

## Usage

```bash
export GEMINI_API_KEY=your-key
./gtarot-web
```

Open `http://localhost:8080`, click **Draw Three Cards**, and read the streamed analysis.

### Configuration

Every flag can also be set with the environment variable shown.

| Flag | Env | Default | Description |
|------|-----|---------|-------------|
| `-port` | `PORT` | `8080` | HTTP server port |
| `-model` | `GEMINI_MODEL` | `gemini-2.5-flash` | Gemini model name |
| `-reversals` | `REVERSALS` | `false` | Allow reversed cards |
| `-trust-proxy` | `TRUST_PROXY` | `false` | Take the client IP from `X-Forwarded-For` (set this behind Traefik) |

`GEMINI_API_KEY` is required and is only ever sent to Google in a request header.

### API

The server keeps no per-reading state. `POST /api/draw` returns the cards and an
encoded `spread` string (for example `fool,ace_of_cups:r,tower`), which the page
passes to `GET /api/spread?cards=...` (JPEG) and `GET /api/interpret?cards=...`
(server-sent events). Unknown, duplicate or missing cards are rejected with 400.

Requests are rate limited per client IP: readings at 1 per 10s (burst 3),
draws and spread images at 1 per 2s (burst 20). Over the limit returns 429.

## Build

Requires Go 1.26+ and Docker.

```bash
make build    # build binary
make test     # go vet + tests with the race detector
make docker   # build registry.starnix.net/library/gtarot-web:<git sha> and :latest
make push     # build and push both tags to Harbor
make clean    # remove binary
```

## Docker

```bash
docker run -p 8080:8080 -e GEMINI_API_KEY=your-key registry.starnix.net/library/gtarot-web
```

The container runs as UID 65532.

## Kubernetes

Deployed via ArgoCD from `usenix17/ArgoCD` (`applications/gtarot-web`). The
`gemini-api-key` secret is synced from OpenBao by External Secrets. Set
`TRUST_PROXY=true` in the Deployment so rate limits apply per visitor rather
than to Traefik's address.

Ingress: `https://tarot.starnix.net`
