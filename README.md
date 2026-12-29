<div align="center">

# 🥔 Batata TCMS

**Gestão de casos de teste, execuções e bugs — simples, rápida e self-hosted.**

Um TCMS moderno para times de QA que não querem pagar caro nem manter servidor complicado.
Um `docker compose up -d` e está no ar.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/execucao-escuro.png">
  <img src="docs/screenshots/execucao.png" alt="Execução de uma run: o progresso no alto, os casos à esquerda e, à direita, os passos do caso atual com os botões de resultado">
</picture>

</div>

---

## Por que existe

Ferramentas como o TestLink pararam no tempo, e as modernas cobram caro por usuário.
O Batata TCMS é a alternativa open-source: leve, bonita e fácil de hospedar.

- **Um processo só.** Sem servidor de banco, sem fila, sem serviços externos.
- **Instalação em minutos.** Um comando e a tela de boas-vindas já pede o nome da sua empresa.
- **Barato.** Cabe em uma VPS pequena, de 1 GB: usa cerca de 90 MB de memória parado e chega a
  400 MB com muita gente ao mesmo tempo.
- **Seu.** Os dados ficam em um arquivo SQLite no seu servidor, e a API é aberta.

<table>
  <tr>
    <td width="50%">
      <img src="docs/screenshots/casos.png" alt="Casos de teste, com a árvore de suítes à esquerda e a lista com filtros à direita">
      <br><b>Casos de teste</b> em suítes, com versões, busca e filtros
    </td>
    <td width="50%">
      <img src="docs/screenshots/relatorio.png" alt="Relatório do projeto, com cobertura, taxa de aprovação, bugs por mês e tempo de correção">
      <br><b>Relatórios</b> por período, versão e módulo
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/screenshots/documentacao.png" alt="Página de documentação de um módulo, com as regras de negócio numeradas e um exemplo">
      <br><b>Documentação</b> do módulo, com as regras de negócio numeradas
    </td>
    <td width="50%">
      <img src="docs/screenshots/regras.png" alt="Cobertura das regras de negócio: quantas têm caso de teste, quais faltam e quais estão com bug">
      <br><b>Cobertura</b> das regras: o que tem teste, o que falta e o que está com bug
    </td>
  </tr>
</table>

As imagens são da loja fictícia que o `npm run demo` cria.

## Instalação

```bash
git clone https://github.com/ValterIversen/batata-tcms.git
cd batata-tcms
docker compose up -d
```

Abra `http://localhost:8080`: a tela de configuração inicial aparece. Enquanto a
imagem não estiver publicada, o Compose constrói a partir do código, o que leva
alguns minutos na primeira vez.

Prefere sem Docker? Com o [Node](https://nodejs.org) 24.7 ou mais novo, baixe o
`batata-tcms.tar.gz` em
[Releases](https://github.com/ValterIversen/batata-tcms/releases). Ele já vem pronto,
sem `npm install`, sobe na mesma porta e cria o banco em `./data`:

```bash
tar xzf batata-tcms.tar.gz
node batata/bin/batata.ts
```

Quer olhar antes de instalar? A partir do código, `npm ci && npm run demo` sobe uma
loja fictícia com meses de casos, execuções, bugs e documentação.

Já usa a versão 1? Os dados continuam no mesmo lugar e abrem sem conversão: veja
[como atualizar](docs/DEPLOY.md#da-versão-1-para-a-2).

Domínio com HTTPS automático, systemd, e-mail, atualização e backup estão no
[guia de instalação](docs/DEPLOY.md), que também recomenda como montar o
[ambiente de teste](docs/DEPLOY.md#ambiente-de-teste-isolado) do seu produto.

## Configuração

Tudo por variáveis de ambiente, todas opcionais:

| Variável | Padrão | O que faz |
|---|---|---|
| `BATATA_PORT` | `8080` | Porta do servidor |
| `BATATA_DATA_DIR` | `./data` | Onde ficam o banco e os anexos |
| `BATATA_URL` | vazio | URL pública; com `https://`, ativa cookies seguros |
| `BATATA_SESSION_TTL` | `168h` | Duração da sessão |
| `BATATA_SECURE_COOKIE` | conforme a URL | Força (ou desliga) o atributo Secure nos cookies |
| `BATATA_SMTP_HOST` | vazio | Servidor de e-mail; liga o "Esqueci minha senha" e a confirmação em duas etapas ([detalhes](docs/DEPLOY.md#e-mail)) |
| `TZ` | do sistema | Fuso das datas exibidas, como `America/Sao_Paulo` |

## Funcionalidades

**Disponível agora**

- [x] Configuração inicial da organização: nome, logo e paleta de 3 cores
- [x] Usuários com senha temporária gerada pelo sistema (SMTP não é obrigatório)
- [x] Confirmação em duas etapas por e-mail, opcional ou exigida de todos
- [x] Perfis editáveis **por projeto**: comece com Dev, PO, QA e Gestor, e mude ou crie os seus
- [x] Projetos com prefixo para IDs, arquivamento e exclusão
- [x] Temas claro e escuro, em português e inglês
- [x] Suítes em árvore, sem limite de profundidade, com arrastar e soltar
- [x] Ações em lote: mover, marcar como prontos e arquivar vários casos
- [x] Casos de teste com passos, prioridade, tipo, tags, dados e IDs como `APP-123`
- [x] Tags compartilhadas por casos, bugs e documentação, sugeridas enquanto você digita
- [x] Importação de casos por planilha CSV ou do **TestLink**, com prévia antes de gravar
- [x] Contas de teste por projeto: login e senha à mão para quem lê ou executa o caso
- [x] Versionamento: versão pronta fica imutável e editar cria um novo rascunho
- [x] Busca e filtros por texto, número, status, prioridade, tipo e tag
- [x] Planos de teste com a versão de cada caso fixada e aviso de versão antiga
- [x] Runs montadas por caso, por filtro (suíte, tag, prioridade) ou por plano inteiro
- [x] Responsáveis na run, com os casos divididos entre eles
- [x] Execuções numeradas e repetíveis, com a versão testada e resultados permanentes
- [x] Tela de execução focada, com atalhos `P` `F` `B` `S` e anexos
- [x] Bugs com gravidade, tags, versão em que apareceu e em que foi corrigido, e link externo (Jira, GitHub)
- [x] Evidências em vídeo, imagem, PDF, CSV ou log, até 100 MB, vistas na própria tela
- [x] Reteste com um clique e histórico de cada mudança do bug
- [x] Bug pré-preenchido a partir do caso que falhou
- [x] Bug report da execução, pronto para imprimir ou salvar em PDF
- [x] Relatórios por período, versão e módulo: cobertura, aprovação, bugs por mês e tempo de correção, com CSV e PDF
- [x] Documentação do projeto em Markdown: páginas dentro de páginas, com modelos, imagens, busca e histórico
- [x] Documentação ligada por tag aos casos e bugs do módulo, e exportada em arquivos `.md`
- [x] Cobertura das regras de negócio: quais têm caso de teste, quais faltam e quais estão com bug em aberto
- [x] Mudanças no sistema registradas na documentação, com a versão, uma linha do tempo, a história de cada regra e aviso nos casos escritos antes
- [x] Início com as execuções em andamento e os bugs em aberto
- [x] API REST `/api/v1` com token pessoal e OpenAPI, para pipelines e agentes de IA
- [x] Skill pronta para o seu agente de IA documentar módulos, mapear casos, testar cartões, executar planos e abrir bugs
- [x] Avisos no Slack, Discord e Google Chat, ou webhooks assinados

O escopo completo está em [docs/ESPECIFICACAO.md](docs/ESPECIFICACAO.md).

## Vindo do TestLink

1. No TestLink, abra a especificação de testes, escolha o projeto ou uma suíte e
   exporte em XML. Marque a opção das palavras-chave, que vem desligada: elas viram
   tags.
2. No Batata, abra **Casos de teste → Importar** e envie o arquivo no cartão
   **TestLink**.
3. Confira a prévia e confirme. Os casos entram como rascunho, e dá para marcar
   vários como prontos de uma vez.

A árvore de suítes, os passos e a prioridade vêm juntos. Anexos, planos e execuções
ficam no TestLink.

## Agentes de IA

O Batata não embute uma IA nem envia dados a terceiros. Ele entrega uma skill
para o agente que você já usa, como o Claude Code:

1. Crie um token em **Minha conta → Tokens de API** e guarde-o na variável de
   ambiente `BATATA_TOKEN`.
2. No projeto, abra **Agente de IA** e baixe a skill, que já vem com o endereço e
   o projeto preenchidos. Descompacte-a na pasta de skills do agente.
3. Peça com as suas palavras: "documente o módulo de cupom", "mapeie os casos do
   checkout", "teste este cartão", "execute o plano Regressivo na versão 3.2.0",
   "reteste os bugs resolvidos".

O agente trabalha com as permissões de quem criou o token, e o que ele registra
aparece com o nome do token. Os casos que ele cria entram como rascunho, e o que
ele escreve na documentação entra como proposta: uma pessoa revisa e aprova.
Antes de testar ou desenvolver, ele lê as páginas do módulo e cita as regras de
negócio pelo número, como `RN-03`. Use só em um
[ambiente de teste isolado](docs/DEPLOY.md#ambiente-de-teste-isolado), porque
testar inclui criar, alterar e apagar dados.

Sem um agente, a tela **Importar** dos casos de teste traz um pedido para colar em
um chat de IA comum, que devolve a planilha pronta para importar.

## Integração com o CI

Crie um token em **Minha conta → Tokens de API** e envie os resultados no fim do
pipeline:

```bash
curl -X POST https://tcms.suaempresa.com/api/v1/projects/APP/results \
  -H "Authorization: Bearer $BATATA_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "run": "CI main",
    "build": "1.2.3",
    "close": true,
    "results": [
      { "case": "APP-1", "status": "passed" },
      { "case": "APP-2", "status": "failed", "comment": "Erro 500 ao salvar" }
    ]
  }'
```

A run é reaproveitada pelo nome e a execução aberta continua de onde parou, então
o pipeline manda sempre o mesmo corpo. Os casos enviados entram na run sozinhos;
para seguir um plano de teste, acrescente `"plan": "Regressivo"`. Casos
desconhecidos voltam em `ignored` em vez de derrubar a rodada. O token pode o que
o perfil de quem o criou permite: aqui, **Executar testes**.

A documentação fica em `/api/docs` e a especificação em `/api/v1/openapi.json`.

### Avisos no chat

Em **Configurações → Webhooks** do projeto, cole a URL de webhook do Slack, do
Discord ou do Google Chat: a mensagem chega pronta quando uma execução termina ou
um bug é registrado. Qualquer outra URL recebe um JSON assinado com HMAC-SHA256.

## Como funciona por dentro

| Camada | Tecnologia |
|---|---|
| Linguagem | TypeScript, executado direto pelo Node 24 |
| Telas | Next.js 16 (App Router) e React 19, montadas no servidor (cerca de 140 KB de JS por tela) |
| Estilo | Tailwind CSS 4 |
| Banco | SQLite, pelo `node:sqlite` que já vem no Node |
| SQL | Consultas escritas à mão, sem ORM |
| Migrations | Arquivos `.sql`, aplicados na subida |
| Senhas | argon2id, pelo `node:crypto` |

Nenhuma dependência é compilada na instalação, então o mesmo pacote serve para
qualquer sistema.

## Desenvolvimento

Requisitos: Node 24.7 ou mais novo.

```bash
npm ci               # instala as dependências
npm run dev          # sobe em http://localhost:8080, recarregando a cada mudança
npm start            # faz o build e sobe como em produção (BATATA_PORT=9000 troca a porta)
npm run demo         # sobe uma loja fictícia, com os dados em data-demo/
npm test             # testes
npm run check        # confere os tipos
npm run e2e          # jornada completa no navegador
npm run perf         # mede as telas com 50 mil casos (a meta é abrir em menos de 300 ms)
npm run screenshots  # refaz as imagens deste README com a loja fictícia
npm run dist         # monta o pacote em dist/batata-tcms.tar.gz
```

O `npm run dev` e o `npm start` leem o `.env` desta pasta, se houver um: é onde fica, por
exemplo, a configuração de [e-mail](docs/DEPLOY.md#e-mail). O que já estiver no ambiente
vale mais que o arquivo, e uma mudança nele só vale depois de subir de novo.

O `e2e` e o `screenshots` usam o navegador do Playwright, que se instala com
`cd e2e && npm ci && npx playwright install chromium`. Para usar o Chrome da máquina,
defina `E2E_CHANNEL=chrome`.

Estrutura:

```
app                 # telas e rotas (Next.js), com as ações de cada formulário
components          # partes das telas; em client/, as que rodam no navegador
lib/domain          # regras e tipos puros
lib/store           # SQLite, consultas e migrations
lib/service         # casos de uso (telas e API usam os mesmos)
lib/api             # API REST /api/v1
lib/web             # sessão, permissões e formulários das telas
lib/docs            # Markdown, comparação de versões, modelos e exportação
lib/agentkit        # skill e pedidos para agentes de IA
lib/i18n            # traduções pt-BR e en
bin                 # servidor, comandos, demonstração e pacote
demo                # conteúdo da loja fictícia
test                # testes
e2e                 # testes de ponta a ponta, com Playwright
```

## Comandos

Sem argumentos, o `bin/batata.ts` sobe o servidor. Ele também traz:

```bash
node bin/batata.ts backup backup.tar.gz          # banco e anexos, com o sistema no ar
node bin/batata.ts reset-password                # lista as contas
node bin/batata.ts reset-password voce@time.com  # gera uma senha temporária
node bin/batata.ts test-email voce@time.com      # testa o envio de e-mails
node bin/batata.ts version
```

No Docker, use `docker compose exec batata /batata <comando>`. O
[guia de instalação](docs/DEPLOY.md#backup-e-restauração) mostra como agendar e
restaurar.

## Contribuindo

Issues e pull requests são bem-vindos. Antes de enviar, rode `npm test` e `npm run check`.

## Licença

[MIT](LICENSE).
