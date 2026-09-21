# Batata TCMS — Especificação do Projeto

Versão consolidada em 20/09/2026. Este documento é a fonte da verdade para o desenvolvimento.

---

## 1. Visão geral

**O que é:** um sistema open-source de gestão de casos de teste (TCMS), com planejamento, execução de testes e relatórios.

**Problema que resolve:** ferramentas como o TestLink estão antigas e sem manutenção. A ideia é ter um TCMS moderno e open-source, instalado com um `docker compose up -d`, de configuração rápida e sem dor de cabeça de manutenção de servidor para quem usa.

**Para quem:** times de QA (de 1 a ~30 pessoas) que querem uma ferramenta simples, bonita e self-hosted.

**Objetivo em uma frase:** um QA consegue instalar e configurar sua organização em poucos cliques e gerir vários projetos e casos de teste.

**Licença:** MIT.

---

## 2. Princípios

1. **Simples:** só o essencial; cada tela tem um objetivo claro.
2. **Elegante:** visual limpo, rápido, com atalhos de teclado para quem executa muitos testes.
3. **Fácil de instalar:** um `docker compose up -d` e está no ar.
4. **Barato:** roda bem em um servidor de ~US$ 5/mês.
5. **Aberto:** API pública e exportação de dados; o usuário nunca fica preso.

---

## 3. Usuários e permissões

Cada instalação atende **uma organização** (self-hosted), com vários projetos.

### 3.1 Papéis

| Papel | Escopo | Pode fazer |
|---|---|---|
| **Root** | Global | Gerir a organização (nome, paleta de cores, logo, configurações globais), criar e arquivar projetos, gerenciar todos os usuários. Existe apenas um. |
| **Admin** | Por projeto | Tudo dentro do projeto: configurações, membros e papéis do projeto, exclusão definitiva de registros arquivados |
| **Membro (QA)** | Por projeto | Criar e editar casos, planos e runs; executar; registrar bugs |
| **Leitor** | Por projeto | Apenas visualizar e ver relatórios |

**Regras:**
- Todas as permissões, inclusive Admin, são atribuídas **projeto a projeto**. Um usuário pode ser Admin no "App Mobile" e Leitor no "Portal Web".
- Um usuário sem papel em um projeto não vê esse projeto em lugar nenhum.
- O **Root** é o único papel global e enxerga tudo.

### 3.2 Primeiro acesso

Quando não houver registro de organização, o sistema mostra uma tela de boas-vindas e configuração, pedindo:

1. Nome da organização
2. E-mail e senha do usuário **Root**
3. Paleta de cores (3 cores)
4. Logo da empresa (45x45)

### 3.3 Cadastro de usuários

- O Root (ou um Admin, dentro do seu projeto) **cria o usuário e o sistema gera uma senha temporária**, exibida na tela para ser repassada pelo canal que quiser.
- No primeiro login, a troca de senha é obrigatória.
- **SMTP é opcional.** Configurado, habilita recuperação de senha por e-mail; sem ele, o Root redefine a senha manualmente.
- Login apenas por **e-mail e senha**, sem integração com outras plataformas.

---

## 4. Glossário (entidades)

| Termo | Significado |
|---|---|
| **Organização** | Registro único com nome, paleta de cores, logo e configurações globais |
| **Projeto** | Um produto ou sistema testado (ex.: "App Mobile", "Portal Web") |
| **Suíte** | Pasta para organizar casos de teste, com subpastas em qualquer profundidade |
| **Caso de teste** | Descrição de um teste, sempre com uma ou mais **versões** |
| **Versão do caso** | O conteúdo do caso em um momento (pré-condições, passos etc.). Uma vez **Pronta**, é imutável |
| **Tipo de caso de teste** | Cadastro configurável com apenas um nome (ex.: End-to-end, Carga, Performance, Smoke, Segurança) |
| **Plano de teste** | Conjunto nomeado de casos com **versões fixadas**, reutilizável em várias runs |
| **Run** | A definição de um ciclo de teste (ex.: "Regressivo v3.2", "Cartão 5213") com seu conjunto de casos |
| **Execução** | Uma tentativa de rodar a run. A mesma run pode ser executada várias vezes ("Regressivo v3.2 — Execução 1", "Execução 2") |
| **Resultado** | O status de um caso dentro de uma execução: Passou, Falhou, Bloqueado, Pulado ou Não executado |
| **Bug** | Um defeito encontrado, com título, descrição, passo a passo, resultado esperado e anexos |
| **Bug report** | Relatório com os bugs de uma execução, para enviar ao time de desenvolvimento |

---

## 5. Funcionalidades

### 5.1 Organização [MVP]
- Tela de configuração inicial (ver 3.2).
- Editar nome, paleta de 3 cores, logo e idioma padrão. Só o Root.
- A paleta é aplicada por variáveis CSS e vale para os temas claro e escuro.

### 5.2 Projetos [MVP]
- Criar, editar e arquivar projetos (Root).
- Campos: nome, descrição e **prefixo** para IDs (ex.: `APP` → casos `APP-123`).
- Gerenciar membros do projeto e seus papéis (Root ou Admin do projeto).

### 5.3 Suítes [MVP]
- Árvore de pastas com subpastas **sem limite de profundidade**.
  Ex.: `Produto → Desconto → Cupom de desconto → Cadastro → (caso) Cadastrar cupom por quantidade`
- Criar, renomear, mover (arrastar e soltar) e arquivar.

### 5.4 Casos de teste [MVP]
- Ficam dentro de uma suíte e podem ser movidos arrastando.
- Campos da **versão** do caso:
  - Título *(obrigatório)*
  - Pré-condições
  - Passos: lista de **ação → resultado esperado**
  - Prioridade: Baixa / Média / Alta / Crítica
  - Tipo de caso de teste (cadastro de 5.5)
  - Automatizado? (sim/não)
  - Tags
  - Status da versão: Rascunho / Pronto / Obsoleto
- **Versionamento:**
  - Toda versão nasce como **Rascunho** e só ela pode ser editada.
  - Ao marcar como **Pronto**, a versão fica imutável.
  - Para alterar um caso Pronto, cria-se uma **nova versão em Rascunho**, cópia da anterior.
  - Todas as versões anteriores ficam consultáveis e continuam utilizáveis em planos de teste.
- Buscar e filtrar por texto, tag, prioridade, tipo e status.
- Duplicar caso e mover vários de uma vez.
- Conteúdo em **texto simples**, sem editor rico.

### 5.5 Tipos de caso de teste [MVP]
- Cadastro com apenas **nome**: criar, editar, inativar e reativar.
- Tipo inativo não aparece em casos novos, mas continua válido nos casos existentes.

### 5.6 Planos de teste [MVP]
- Criar, editar, ativar e inativar.
- Campos: nome e descrição.
- Vincula vários casos, **cada um com a versão escolhida** (por padrão, a última versão Pronta).
- Serve para montar runs rapidamente, adicionando o plano inteiro de uma vez.

### 5.7 Runs e execuções [MVP]
- **Run:** nome, descrição, ambiente (ex.: Staging), versão/build e responsáveis.
- O conjunto de casos é montado escolhendo individualmente, por suíte, por filtro/tag ou **adicionando um plano de teste inteiro**.
- Só entram casos com versão **Pronta**, e a versão usada fica registrada na run.
- **Execuções:** a run pode ser executada várias vezes. Cada execução é numerada, guarda seus próprios resultados e eles ficam permanentes.
- Atribuir casos a QAs diferentes dentro de uma execução.
- **Tela de execução** focada:
  - Um caso por vez, com seus passos.
  - Resultado do caso e, opcionalmente, de cada passo.
  - Comentário e anexos (prints, vídeos).
  - Atalhos: `P` passou, `F` falhou, `B` bloqueado, `S` pulado, `→` próximo.
  - Ao marcar **Falhou**, oferece "Criar bug" já preenchido com os dados do caso.
- Barra de progresso da execução.
- Encerrar a execução deixa os resultados somente leitura.

### 5.8 Bugs [MVP]
- Campos: título, descrição, passos para reproduzir, resultado atual vs. esperado, severidade (Baixa/Média/Alta/Crítica), status (Aberto / Em correção / Resolvido / Fechado / Não é bug), ambiente, anexos, responsável.
- Ligação opcional com o caso e com a **execução** em que foi encontrado.
- Campo de **link externo** (Jira, GitHub Issue etc.).

### 5.9 Bug report [MVP]
- Relatório dos bugs de uma execução, pronto para enviar ao desenvolvedor.
- Traz passo a passo, severidade e anexos de cada bug.
- Exportável em PDF.

### 5.10 Relatórios [MVP]
- **Por execução:** % de aprovação, resultados por status, falhas com os bugs ligados.
- **Por projeto:** evolução da taxa de aprovação ao longo das execuções e cobertura (casos executados vs. total).
- **Bugs:** por severidade, por status e abertos ao longo do tempo.
- Exportar em **PDF** e **CSV**.
- **[Depois]** Link público de leitura para compartilhar um relatório.

### 5.11 API e integração com CI [MVP]
- API REST em `/api/v1` com autenticação por **token pessoal** revogável.
- Endpoints:
  - Enviar resultados de testes automatizados, em lote ou um a um, informando run, plano de teste e resultado.
  - Criar bug, em lote ou um a um, com título, descrição, passo a passo e anexo opcional.
- Documentação em **OpenAPI/Swagger**.
- **Webhooks** (ex.: avisar no Slack quando uma execução termina).

---

## 6. Fluxos principais

1. **Instalação:** `docker compose up -d` → acessa a URL → configura a organização → cria o Root → cria o primeiro projeto.
2. **Escrever casos:** cria suítes → escreve casos com passos → marca a versão como "Pronto".
3. **Executar regressão ou cartão:** cria a run → adiciona casos individualmente ou um plano inteiro → atribui ao time → cada um executa na tela de execução → falhas geram bugs → encerra a execução.
4. **Bug report:** após encerrar a execução, gera o relatório de bugs com passo a passo e anexos.
5. **Relatório para a gestão:** abre o relatório da execução → exporta PDF → envia.
6. **CI:** o pipeline roda os testes automatizados → envia os resultados em lote ou um a um → cria bugs em lote ou um a um.

---

## 7. Regras de negócio

- Só versões **Prontas** entram em uma run ou plano de teste.
- Versão **Pronta** é imutável; editar exige criar uma nova versão em **Rascunho**.
- Só versões em **Rascunho** podem ser editadas.
- **Execução encerrada** não pode mais ser alterada.
- O resultado guarda a versão do caso usada, então editar o caso depois **não altera** execuções passadas.
- Excluir é **arquivar** (recuperável) para projetos, suítes, casos e runs. A exclusão definitiva é do Root ou do Admin do projeto.

---

## 8. Telas

| Tela | Conteúdo principal |
|---|---|
| Primeiro acesso | Configuração da organização e criação do Root |
| Login | E-mail e senha; troca obrigatória da senha temporária |
| Dashboard | Execuções em andamento, bugs abertos recentes, atalhos |
| Casos de teste | Árvore de suítes à esquerda; detalhes e passos ao centro e à direita |
| Planos de teste | Lista e montagem do plano, com escolha das versões |
| Runs | Lista de runs e suas execuções |
| Execução | Lista de casos à esquerda (cinza = não executado, verde = passou, vermelho = falhou) com os bugs ao final; um caso por vez à direita, com passos, botões de resultado e atalhos |
| Bugs | Lista com filtros e detalhe |
| Bug report | Relatório da execução, com exportação em PDF |
| Relatórios | Gráficos e exportação |
| Configurações | Organização, usuários, projetos, tipos de caso, tokens de API |

- **Temas:** claro e escuro, ambos usando a paleta da organização.
- **Idiomas:** português e inglês desde o início (i18n), com preferência por usuário.
- **Referência visual:** livre, desde que limpa e agradável.

---

## 9. Stack e arquitetura

| Camada | Escolha | Por quê |
|---|---|---|
| Linguagem | **Go 1.23+** | Binário único, rápido, sem runtime para instalar |
| HTTP | `net/http` padrão + `chi` para middlewares | O roteador padrão já resolve; menos dependência |
| HTML | **templ** | Templates compilados e tipados |
| Interatividade | **HTMX + Alpine.js** | Telas dinâmicas sem SPA, com ~15 KB de JS |
| CSS | **Tailwind (CLI standalone)** | Sem necessidade de Node no build |
| Banco | **SQLite** (`modernc.org/sqlite`, Go puro) | Mantém o binário único, sem dependências |
| SQL | **sqlc** | SQL escrito à mão, com código Go tipado gerado |
| Migrations | **goose**, embutidas no binário | Rodam sozinhas ao iniciar |
| Auth | Própria, com **argon2id** e cookie de sessão | Simples em Go, sem dependência pesada |
| Gráficos | **SVG gerado no servidor** | Sem JS de gráfico e funciona no PDF |
| PDF | **CSS de impressão** | Evita embutir um Chromium |
| Build | **GoReleaser** + imagem Docker distroless | Binário multiplataforma a cada tag |

### Estrutura de pastas

```
cmd/batata/main.go          # config, DB, migrations, rotas
internal/
├── domain/                 # tipos e regras puras, sem dependências
├── store/                  # interfaces + implementação SQLite (sqlc)
│   ├── queries/*.sql
│   └── migrations/*.sql
├── service/                # casos de uso (telas e API usam os mesmos)
├── web/                    # handlers HTML + templates templ
├── api/v1/                 # API REST (JSON + token)
├── auth/                   # sessões, argon2id, tokens
├── i18n/                   # traduções pt-BR e en
└── assets/                 # CSS e JS compilados (embed.FS)
```

**Regras:** `domain` não importa nada externo; `service` concentra os casos de uso e é usado tanto pelas telas quanto pela API; `web` e `api` só traduzem entrada e saída.

---

## 10. Requisitos não funcionais

- **Desempenho:** telas principais abrem em < 300 ms com 50 mil casos.
- **Segurança:** senhas com argon2id, proteção CSRF, limite de tentativas de login, tokens de API revogáveis.
- **Backup:** documentar backup e restauração do SQLite e dos anexos, sem custo adicional.
- **Acessibilidade:** navegação por teclado e contraste adequado.
- **Testes:** unitários nos services e E2E (Playwright) nos fluxos principais.

---

## 11. Fora do escopo (por enquanto)

- App mobile
- Multi-organização (SaaS) na mesma instalação
- Gestão de requisitos
- Execução de testes automatizados (o TCMS só recebe resultados)
- Bug bash como sessão com participantes e painel ao vivo
- Login social (Google, GitHub)

---

## 12. Entregas (fases)

1. **Fundação:** estrutura do projeto, Docker, setup inicial da organização, autenticação, usuários, projetos e permissões.
2. **Casos de teste:** suítes, tipos, casos, versionamento, busca e filtros.
3. **Planos de teste:** criação e vínculo de casos com versões.
4. **Runs e execuções:** criação, tela de execução, resultados e reexecução.
5. **Bugs e bug report:** cadastro, ligação com execuções e relatório em PDF.
6. **Relatórios:** gráficos e exportação.
7. **API e CI:** tokens, `/api/v1`, OpenAPI e webhooks.
8. **Acabamento:** README, guias de deploy, temas, i18n e polimento visual.

Ao final de cada fase: funcionando, testado e com commit.
