FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rotator ./cmd/rotator

FROM alpine:3

RUN apk add --no-cache ca-certificates su-exec \
  && adduser -D -H -u 10001 rotator

WORKDIR /app
COPY --from=build /out/rotator /app/rotator
COPY --from=build /src/migrations /app/migrations
COPY entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/entrypoint.sh \
  && mkdir -p /app/logs/backend /app/data \
  && chown -R rotator:rotator /app/logs /app/data

ARG ROTATOR_PORT=8787
ENV ROTATOR_PORT=${ROTATOR_PORT}
EXPOSE ${ROTATOR_PORT}
ENTRYPOINT ["/app/entrypoint.sh"]
