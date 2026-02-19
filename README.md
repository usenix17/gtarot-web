# gtarot-web

A web app that draws a three-card tarot spread and streams a Jungian psychological interpretation via the Gemini API.

Built on [gtarot](https://github.com/usenix17/gtarot) — all 78 Rider-Waite card images are embedded in the binary.

## Usage

```bash
export GEMINI_API_KEY=your-key
./gtarot-web
```

Open `http://localhost:8080`, click **Draw Three Cards**, and read the streamed analysis.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-port` | `8080` | HTTP server port |
| `-model` | `gemma-3-4b-it` | Gemini model name |

## Prerequisites

- Go 1.25+
- Docker (for container builds)

## Build

### From source

```bash
go mod download
CGO_ENABLED=0 go build -o gtarot-web .
```

### Using Make

```bash
make build    # build binary
make docker   # build docker image (astrognome/gtarot-web)
make clean    # remove binary
```

## Docker

```bash
docker run -p 8080:8080 -e GEMINI_API_KEY=your-key astrognome/gtarot-web
```

## Kubernetes

Deployed via ArgoCD. Create the API key secret before syncing:

```bash
kubectl create secret generic gemini-api-key -n gtarot-web \
  --from-literal=GEMINI_API_KEY=your-key
```

Ingress: `https://tarot.starnix.net`
