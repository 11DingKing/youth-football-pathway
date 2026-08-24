FROM --platform=$BUILDPLATFORM golang:1.25.6-alpine AS build

ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/pathway ./cmd/server

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S pathway \
    && adduser -S -G pathway pathway \
    && mkdir -p /app/data \
    && chown -R pathway:pathway /app

WORKDIR /app
COPY --from=build /out/pathway /app/pathway

USER pathway
EXPOSE 8080
ENV APP_ADDRESS=:8080 \
    APP_DATABASE_PATH=/app/data/pathway.db
VOLUME ["/app/data"]
HEALTHCHECK --interval=5s --timeout=2s --start-period=5s --retries=10 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["/app/pathway"]
