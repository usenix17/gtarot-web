FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gtarot-web .

FROM alpine:3.23
COPY --from=build /gtarot-web /gtarot-web
# Unprivileged UID; static assets and cards are embedded in the binary.
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/gtarot-web"]
