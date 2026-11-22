# golang.org/x/time v0.11 requires Go 1.23.
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.2

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /out/api /api
COPY --from=build /go/bin/migrate /migrate
COPY migrations /migrations
EXPOSE 8080
USER nobody
ENTRYPOINT ["/api"]
