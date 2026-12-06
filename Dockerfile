FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
# Generate go.sum when the repository does not yet contain one.
RUN go mod tidy
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dujiao-next-bot .

FROM alpine:3.21
RUN adduser -D -H -u 10001 bot
WORKDIR /app
COPY --from=build /out/dujiao-next-bot /app/dujiao-next-bot
RUN mkdir -p /app/data && chown -R bot:bot /app
USER bot
ENV DATABASE_PATH=/app/data/bot.db
VOLUME ["/app/data"]
ENTRYPOINT ["/app/dujiao-next-bot"]
