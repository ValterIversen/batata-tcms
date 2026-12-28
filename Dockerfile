# syntax=docker/dockerfile:1

# ---------- build ----------
# O pacote não tem nada compilado para uma arquitetura só. O build roda na da máquina,
# e a imagem arm64 não depende de emulação.
FROM --platform=$BUILDPLATFORM node:24-alpine AS builder

WORKDIR /src

# As dependências ficam em uma camada própria para aproveitar o cache.
COPY package.json package-lock.json ./
RUN npm ci --no-fund --no-audit

COPY . .
RUN npm run dist

# O diretório de dados nasce com o dono certo: a imagem roda como um usuário sem
# privilégios, e o volume herda essa permissão.
RUN mkdir -p /out/data && chown 65532:65532 /out/data

# ---------- runtime ----------
FROM node:24-alpine

COPY --from=builder /src/dist/batata /app
COPY --from=builder --chown=65532:65532 /out/data /data

# Mantém o "docker compose exec batata /batata <comando>" das versões anteriores.
RUN ln -s /app/bin/batata.ts /batata

LABEL org.opencontainers.image.source="https://github.com/ValterIversen/batata-tcms" \
      org.opencontainers.image.licenses="MIT"

# O volume guarda o banco e os anexos.
VOLUME ["/data"]

ENV BATATA_DATA_DIR=/data \
    BATATA_PORT=8080

EXPOSE 8080

# O mesmo usuário das versões anteriores, dono dos dados que já existem.
USER 65532:65532

ENTRYPOINT ["/batata"]
