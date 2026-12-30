FROM golang:1.27.5-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git
COPY go.mod go.sum ./
# eva-storage is a private module; authenticate with the build secret.
RUN --mount=type=secret,id=github_pat \
    go env -w GONOSUMDB=github.com/gclkaze/* && \
    go env -w GOPRIVATE=github.com/gclkaze/* && \
    GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0="url.https://x-access-token:$(cat /run/secrets/github_pat)@github.com/.insteadOf" \
    GIT_CONFIG_VALUE_0="https://github.com/" \
    go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o modrepo-server .
# Third-party notices: every licence and notice file of the modules the binaries link, and Go's own.
RUN set -e; out=/app/THIRD_PARTY_NOTICES.md; \
    CGO_ENABLED=0 GOOS=linux go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' . | sort -u > /tmp/mods; \
    { echo "# Third-party notices"; echo "MPL-2.0 components are unmodified; their source is at the module path and version named."; \
      echo; echo "## Go"; cat "$(go env GOROOT)/LICENSE"; } > "$out"; \
    while IFS='|' read -r path version dir; do \
      case "$path" in github.com/gclkaze/*) continue ;; esac; \
      found=; for f in "$dir"/LICENSE* "$dir"/License* "$dir"/LICENCE*"$dir"/COPYING*; do [ -f "$f" ] && found="$found $f"; done; \
      [ -n "$found" ] || { echo "no licence file: $path"; exit 1; }; \
      for f in $found "$dir"/NOTICE*; do if [ -f "$f" ]; then { printf '\n## %s %s: %s\n\n' "$path" "$version" "${f##*/}"; cat "$f"; } >> "$out"; fi; done; \
    done < /tmp/mods

FROM alpine:3.19
WORKDIR /app
RUN adduser -D -H -u 10001 eva && \
    mkdir -p /data/modules /data/releases && chown 10001 /data/modules /data/releases
COPY --from=builder /app/modrepo-server .
COPY --from=builder /app/THIRD_PARTY_NOTICES.md .
# The server reads internal/config/application.properties next to the binary. The image carries the
# container file, which has no secret and no host: the database and the JWT secret come from
# MODREPO_DB_HOST, MODREPO_DB_PORT, MODREPO_DB_NAME, MODREPO_DB_USER, MODREPO_DB_PASSWORD and MODREPO_JWT_SECRET.
COPY --from=builder /app/internal/config/application.container.properties ./internal/config/application.properties
USER 10001
VOLUME ["/data/modules", "/data/releases"]
EXPOSE 8110
ENTRYPOINT ["./modrepo-server"]
