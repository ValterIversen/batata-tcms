<div align="center">

# 🥔 Batata TCMS

**Gestão de casos de teste, execuções e bugs — simples, rápida e self-hosted.**

Um TCMS moderno para times de QA que não querem pagar caro nem manter servidor complicado.
Um binário, um `docker compose up -d`, e está no ar.

</div>

---

## Por que existe

Ferramentas como o TestLink pararam no tempo, e as modernas cobram caro por usuário.
O Batata TCMS é a alternativa open-source: leve, bonita e fácil de hospedar.

- **Um binário só.** Sem Node, sem servidor de banco, sem dependências externas.
- **Instalação em minutos.** Um comando e a tela de boas-vindas já pede o nome da sua empresa.
- **Barato.** Roda folgado em uma VPS de US$ 5/mês, usando cerca de 30 MB de memória.
- **Seu.** Os dados ficam em um arquivo SQLite no seu servidor, e a API é aberta.

## Instalação

### Docker Compose (recomendado)

```bash
git clone https://github.com/valteriversen/batata-tcms.git
cd batata-tcms

# Opcional: HTTPS automático com seu domínio
echo "BATATA_DOMAIN=tcms.suaempresa.com" > .env
echo "BATATA_URL=https://tcms.suaempresa.com" >> .env

docker compose up -d
```

Acesse a URL e a tela de configuração inicial aparece.

### Binário único

```bash
curl -L https://github.com/valteriversen/batata-tcms/releases/latest/download/batata-linux-amd64 -o batata
chmod +x batata
./batata
```

Sobe em `http://localhost:8080` e cria o banco em `./data`.

## Configuração

Tudo por variáveis de ambiente, todas opcionais:

| Variável | Padrão | O que faz |
|---|---|---|
| `BATATA_PORT` | `8080` | Porta do servidor |
| `BATATA_DATA_DIR` | `./data` | Onde ficam o banco e os anexos |
| `BATATA_URL` | vazio | URL pública; com `https://`, ativa cookies seguros |
| `BATATA_SESSION_TTL` | `168h` | Duração da sessão |
| `BATATA_SECURE_COOKIE` | conforme a URL | Força (ou desliga) o atributo Secure nos cookies |

## Funcionalidades

**Disponível agora**

- [x] Configuração inicial da organização: nome, logo e paleta de 3 cores
- [x] Usuários com senha temporária gerada pelo sistema (SMTP não é obrigatório)
- [x] Permissões **por projeto**: Admin, Membro e Leitor, além do Root global
- [x] Projetos com prefixo para IDs, arquivamento e exclusão
- [x] Temas claro e escuro, em português e inglês
- [x] Suítes em árvore, sem limite de profundidade, com arrastar e soltar
- [x] Casos de teste com passos, prioridade, tipo, tags e IDs como `APP-123`
- [x] Versionamento: versão pronta fica imutável e editar cria um novo rascunho
- [x] Busca e filtros por texto, número, status, prioridade, tipo e tag
- [x] Planos de teste com a versão de cada caso fixada e aviso de versão antiga
- [x] Runs montadas por caso, por suíte ou por plano inteiro
- [x] Execuções numeradas e repetíveis, com resultados permanentes
- [x] Tela de execução focada, com atalhos `P` `F` `B` `S` e anexos
- [x] Bugs com severidade, situação, anexos e link externo (Jira, GitHub)
- [x] Bug pré-preenchido a partir do caso que falhou
- [x] Bug report da execução, pronto para imprimir ou salvar em PDF
- [x] Relatórios de cobertura, evolução da aprovação e bugs, com CSV e PDF
- [x] API REST `/api/v1` com token pessoal, OpenAPI e webhooks assinados

O escopo completo está em [docs/ESPECIFICACAO.md](docs/ESPECIFICACAO.md).

## Integração com o CI

Crie um token em **Minha conta → Tokens de API** e envie os resultados no fim do
pipeline:

```bash
curl -X POST https://tcms.suaempresa.com/api/v1/projects/APP/results \
  -H "Authorization: Bearer $BATATA_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "run": "CI main",
    "plan": "Regressivo",
    "build": "1.2.3",
    "close": true,
    "results": [
      { "case": "APP-1", "status": "passed" },
      { "case": "APP-2", "status": "failed", "comment": "Erro 500 ao salvar" }
    ]
  }'
```

A run é reaproveitada pelo nome e a execução aberta continua de onde parou, então
o pipeline manda sempre o mesmo corpo. Casos desconhecidos voltam em `ignored`
em vez de derrubar a rodada.

A documentação fica em `/api/docs` e a especificação em `/api/v1/openapi.json`.
Webhooks por projeto avisam quando uma execução termina ou um bug é registrado,
assinados com HMAC-SHA256.

## Como funciona por dentro

| Camada | Tecnologia |
|---|---|
| Linguagem | Go 1.27 |
| Telas | templ + HTMX + Alpine.js (cerca de 15 KB de JS) |
| Estilo | Tailwind CSS 4 |
| Banco | SQLite em Go puro (`modernc.org/sqlite`), sem CGO |
| SQL | sqlc, com as consultas escritas à mão |
| Migrations | goose, embutidas e aplicadas na subida |
| Senhas | argon2id |

Tudo — HTML, CSS, JS, traduções e migrations — vai embutido no binário.

## Desenvolvimento

Requisitos: Go 1.27 ou mais novo. O resto o Makefile baixa.

```bash
make run    # sobe em http://localhost:8080
make dev    # com recarga automática de templates e CSS
make test   # testes
make lint   # gofmt + go vet
make build  # binário em bin/batata
```

Estrutura:

```
cmd/batata          # ponto de entrada
internal/domain     # regras e tipos puros
internal/store      # SQLite, queries e migrations
internal/service    # casos de uso (telas e API usam os mesmos)
internal/web        # handlers, templates e assets
internal/i18n       # traduções pt-BR e en
```

## Backup

Todo o estado vive em um diretório:

```bash
docker compose stop batata
docker run --rm -v batata-tcms_batata-data:/data -v $(pwd):/backup alpine \
  tar czf /backup/batata-backup.tar.gz -C /data .
docker compose start batata
```

Para backup contínuo, o [Litestream](https://litestream.io) replica o SQLite para S3 ou R2 por centavos.

## Contribuindo

Issues e pull requests são bem-vindos. Antes de enviar, rode `make lint` e `make test`.

## Licença

[MIT](LICENSE).
