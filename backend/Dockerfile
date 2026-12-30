FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rotator ./cmd/rotator

FROM alpine:3

RUN apk add --no-cache ca-certificates \
  && adduser -D -H -u 10001 rotator

WORKDIR /app
COPY --from=build /out/rotator /app/rotator
COPY --from=build /src/migrations /app/migrations
RUN mkdir -p /app/data && chown -R rotator:rotator /app/data

USER rotator
EXPOSE 8787
ENTRYPOINT ["/app/rotator"]
