# Stage 1 (Build)
FROM golang:1.27.2-alpine AS builder

ARG VERSION
RUN apk add --update --no-cache git make mailcap
WORKDIR /app/
COPY go.mod go.sum /app/
RUN go mod download
COPY . /app/
RUN CGO_ENABLED=0 go build \
    -ldflags="-s -w -X github.com/fernsehheft/Luxo-Wings/system.Version=$VERSION" \
    -v \
    -trimpath \
    -o luxo-wings \
    wings.go
RUN echo "ID=\"distroless\"" > /etc/os-release

# Stage 2 (Final)
FROM gcr.io/distroless/static:latest
COPY --from=builder /etc/os-release /etc/os-release
COPY --from=builder /etc/mime.types /etc/mime.types

COPY --from=builder /app/luxo-wings /usr/bin/

ENTRYPOINT ["/usr/bin/luxo-wings"]
CMD ["--config", "/etc/luxodactyl/config.yml"]

EXPOSE 8080 2022
