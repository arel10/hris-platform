FROM golang:1.26-alpine AS build
WORKDIR /src

ARG VERSION=dev
ARG COMMIT=none
ARG BUILT_AT=unknown

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X hris/internal/buildinfo.Version=${VERSION} -X hris/internal/buildinfo.Commit=${COMMIT} -X hris/internal/buildinfo.BuiltAt=${BUILT_AT}" \
    -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rotate-keys ./cmd/rotate-keys \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pdp-anonymize ./cmd/pdp-anonymize

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build /out/rotate-keys /usr/local/bin/rotate-keys
COPY --from=build /out/pdp-anonymize /usr/local/bin/pdp-anonymize
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD ["/api", "-healthcheck"]
ENTRYPOINT ["/api"]
