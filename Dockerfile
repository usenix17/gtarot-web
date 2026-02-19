FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /gtarot-web .

FROM alpine:3.21
COPY --from=build /gtarot-web /gtarot-web
COPY static/ /static/
EXPOSE 8080
ENTRYPOINT ["/gtarot-web"]
