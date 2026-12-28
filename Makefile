TAILWIND_VERSION := v4.3.3
TAILWIND := bin/tailwindcss
CSS_IN := internal/assets/css/app.css
CSS_OUT := internal/assets/static/app.css

# A mesma porta do servidor, para o "make dev" acompanhar.
BATATA_PORT ?= 8080
export BATATA_PORT

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

# Detecta a plataforma para baixar o Tailwind standalone certo.
UNAME_S := $(shell uname -s)
UNAME_M := $(shell uname -m)
ifeq ($(UNAME_S),Darwin)
	ifeq ($(UNAME_M),arm64)
		TAILWIND_TARGET := macos-arm64
	else
		TAILWIND_TARGET := macos-x64
	endif
else
	ifeq ($(UNAME_M),aarch64)
		TAILWIND_TARGET := linux-arm64
	else
		TAILWIND_TARGET := linux-x64
	endif
endif

.PHONY: help
help: ## Mostra os comandos disponíveis
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

$(TAILWIND):
	@mkdir -p bin
	curl -fsSL -o $(TAILWIND) \
		https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-$(TAILWIND_TARGET)
	chmod +x $(TAILWIND)

.PHONY: generate
generate: $(TAILWIND) ## Gera os templates e o CSS
	go tool templ generate
	$(TAILWIND) -i $(CSS_IN) -o $(CSS_OUT) --minify

.PHONY: build
build: generate ## Compila o binário em bin/batata
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/batata ./cmd/batata

.PHONY: dist
dist: generate ## Compila os binários de todas as plataformas em dist/
	rm -rf dist && mkdir dist
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=; \
		if [ $$os = windows ]; then ext=.exe; fi; \
		echo "dist/batata-$$os-$$arch$$ext"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o dist/batata-$$os-$$arch$$ext ./cmd/batata || exit 1; \
	done
	cd dist && shasum -a 256 batata-* > checksums.txt

.PHONY: run
run: generate ## Sobe o servidor localmente (BATATA_PORT troca a porta)
	go run ./cmd/batata

.PHONY: demo
demo: generate ## Sobe uma loja fictícia, com meses de dados em data-demo/, para conhecer o sistema
	BATATA_DATA_DIR=data-demo go run ./cmd/demo
	BATATA_DATA_DIR=data-demo go run ./cmd/batata

.PHONY: dev
dev: $(TAILWIND) ## Sobe com recarga automática de templates e CSS
	$(TAILWIND) -i $(CSS_IN) -o $(CSS_OUT) --watch & \
	go tool templ generate --watch --proxy="http://localhost:$(BATATA_PORT)" --cmd="go run ./cmd/batata"

.PHONY: test
test: ## Roda os testes
	go tool templ generate
	go test ./...

.PHONY: perf
perf: generate ## Mede as telas principais num projeto com 50 mil casos (BATATA_PERF_CASES troca o tamanho)
	BATATA_PERF=1 go test -run TestPerformance -count=1 -v ./internal/web/

.PHONY: e2e
e2e: build ## Roda a jornada completa no navegador (E2E_CHANNEL=chrome usa o Chrome instalado)
	cd e2e && npm ci --no-fund --no-audit && npx playwright test

.PHONY: screenshots
screenshots: build ## Refaz as imagens do README com a loja fictícia
	cd e2e && npm ci --no-fund --no-audit && node capturas.js

.PHONY: lint
lint: ## Verifica formatação e problemas comuns
	gofmt -l .
	go vet ./...

.PHONY: clean
clean: ## Remove artefatos de build (os dados em data/ ficam)
	rm -rf bin dist
	find . -name '*_templ.go' -delete

.PHONY: docker
docker: ## Constrói a imagem Docker
	docker build --build-arg VERSION=$(VERSION) -t batata-tcms:local .
