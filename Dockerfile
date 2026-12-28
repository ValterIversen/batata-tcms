# syntax=docker/dockerfile:1

# ---------- build ----------
# O build roda na arquitetura da máquina e só o Go compila para a de destino:
# assim a imagem arm64 não depende de emulação.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

ARG TAILWIND_VERSION=v4.3.3
ARG BUILDARCH

# O Tailwind standalone para musl é um binário C++ e precisa da libstdc++.
RUN apk add --no-cache curl libstdc++ libgcc

WORKDIR /src

# As dependências ficam em uma camada própria para aproveitar o cache.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# O Tailwind standalone dispensa Node no build.
RUN case "${BUILDARCH}" in \
      amd64) TW="tailwindcss-linux-x64-musl" ;; \
      arm64) TW="tailwindcss-linux-arm64-musl" ;; \
      *) echo "arquitetura não suportada: ${BUILDARCH}" && exit 1 ;; \
    esac && \
    curl -fsSL -o /usr/local/bin/tailwindcss \
      "https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND_VERSION}/${TW}" && \
    chmod +x /usr/local/bin/tailwindcss

RUN go tool templ generate && \
    tailwindcss -i internal/assets/css/app.css -o internal/assets/static/app.css --minify

# CGO desligado: o driver SQLite é Go puro, então o binário é estático.
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/batata ./cmd/batata

# O diretório de dados nasce com o dono certo: a imagem distroless roda como
# usuário sem privilégios e o volume herda essa permissão.
RUN mkdir -p /out/data && chown -R 65532:65532 /out/data

# ---------- runtime ----------
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/batata /batata
COPY --from=builder --chown=nonroot:nonroot /out/data /data

LABEL org.opencontainers.image.source="https://github.com/ValterIversen/batata-tcms" \
      org.opencontainers.image.licenses="MIT"

# O volume guarda o banco e os anexos.
VOLUME ["/data"]

ENV BATATA_DATA_DIR=/data \
    BATATA_PORT=8080

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/batata"]
