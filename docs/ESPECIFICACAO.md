# Batata TCMS — Especificação do Projeto

Versão consolidada em 27/12/2026. Este documento é a fonte da verdade para o desenvolvimento.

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

### 3.1 Perfis

O que cada pessoa pode fazer vem do **perfil** dela em cada projeto. O **Root** é a única conta fora dos perfis: existe apenas um, ele enxerga e pode tudo, cuida da organização e dos usuários e é quem monta os perfis.

A instalação começa com quatro perfis, e o Root pode editar, criar e excluir:

| Permissão | Dev | PO | QA | Gestor |
|---|:-:|:-:|:-:|:-:|
| **Gerenciar casos de teste:** criar, editar, mover, importar e arquivar casos, suítes e contas de teste | ✓ | ✓ | ✓ | ✓ |
| **Criar planos de teste:** montar planos e editar os que criou | ✓ | ✓ | ✓ | ✓ |
| **Gerenciar planos de teste:** editar e inativar qualquer plano | – | ✓ | ✓ | ✓ |
| **Executar testes:** criar runs, registrar resultados e encerrar execuções | ✓ | – | ✓ | ✓ |
| **Registrar bugs:** abrir bugs e editar os que abriu | ✓ | ✓ | ✓ | ✓ |
| **Gerenciar bugs:** editar qualquer bug, retestar, fechar e reabrir | – | – | ✓ | ✓ |
| **Escrever na documentação:** criar, editar e arquivar páginas, e aprovar as propostas da IA | ✓ | ✓ | ✓ | ✓ |
| **Ver relatórios** do projeto | – | – | – | ✓ |
| **Gerenciar projetos:** criar projetos e cuidar dos que participa (configurações, pessoas, webhooks e exclusão definitiva do que foi arquivado) | – | – | – | ✓ |

**Regras:**
- Cada pessoa tem **um perfil por projeto**, e pode ser QA em um e Gestor em outro. O perfil em si é o mesmo em todos: mudar uma permissão vale na hora para todo mundo que o usa.
- Quem participa do projeto **vê** casos, planos, runs, bugs, documentação e contas de teste, seja qual for o perfil. Quem não participa não vê o projeto em lugar nenhum.
- "Gerenciar" planos ou bugs já inclui "criar".
- Quem é **responsável** por um bug avisa que começou (**Em correção**) e que corrigiu (**Resolvido**), mesmo sem gerenciar bugs.
- Ninguém muda o próprio perfil nem sai do projeto por conta própria: só outra pessoa que gerencia o projeto, ou o Root. Assim, nenhum projeto fica sem gestor por engano.
- Um perfil em uso não pode ser excluído.

### 3.2 Primeiro acesso

Quando não houver registro de organização, o sistema mostra uma tela de boas-vindas e configuração, pedindo:

1. Nome da organização
2. E-mail e senha do usuário **Root**
3. Paleta de cores (3 cores)
4. Logo da empresa (45x45)

### 3.3 Cadastro de usuários

- O Root, ou quem gerencia um projeto, **cria o usuário e o sistema gera uma senha temporária**, exibida na tela para ser repassada pelo canal que quiser. Pela tela do projeto, a pessoa já entra nele com o perfil escolhido.
- No primeiro login, a troca de senha é obrigatória.
- Trocar ou redefinir a senha encerra a conta nos outros aparelhos: quem troca por desconfiar de alguém não deixa uma sessão aberta para trás.
- **SMTP é opcional.** Configurado, habilita a recuperação de senha e a confirmação em duas etapas; sem ele, o Root redefine a senha manualmente.
- Login por **e-mail e senha**, sem integração com outras plataformas.
- **Confirmação em duas etapas por e-mail.** Depois da senha, o sistema pede um código de 6 números, que vale por 10 minutos e uma vez só. Cada um liga a sua, confirmando um código; o Root pode exigir de todos. Senha e código dividem o mesmo limite de 5 erros em 15 minutos, e uma conta recebe no máximo 5 códigos nesse tempo.
- Sem SMTP, a segunda etapa fica suspensa e só a senha é pedida, com um aviso no log: é a saída quando o envio de e-mails para de funcionar.
- Trocar o próprio e-mail pede a senha atual, porque ele recebe o link de recuperação e o código. Com a segunda etapa ligada, o endereço novo precisa ser confirmado com outro código.

---

## 4. Glossário (entidades)

| Termo | Significado |
|---|---|
| **Organização** | Registro único com nome, paleta de cores, logo e configurações globais |
| **Projeto** | Um produto ou sistema testado (ex.: "App Mobile", "Portal Web") |
| **Perfil** | Conjunto de permissões com nome (ex.: Dev, PO, QA, Gestor). Cada pessoa tem um por projeto |
| **Suíte** | Pasta para organizar casos de teste, com subpastas em qualquer profundidade |
| **Caso de teste** | Descrição de um teste, sempre com uma ou mais **versões** |
| **Versão do caso** | O conteúdo do caso em um momento (pré-condições, passos etc.). Uma vez **Pronta**, é imutável |
| **Conta de teste** | Login e senha de um usuário do sistema testado, cadastrados no projeto e usados por vários casos |
| **Tipo de caso de teste** | Cadastro configurável com apenas um nome (ex.: End-to-end, Carga, Performance, Smoke, Segurança) |
| **Plano de teste** | Conjunto nomeado de casos com **versões fixadas**, reutilizável em várias runs |
| **Run** | A definição de um ciclo de teste (ex.: "Regressivo v3.2", "Cartão 123") com seu conjunto de casos |
| **Execução** | Uma tentativa de rodar a run. A mesma run pode ser executada várias vezes ("Regressivo v3.2 — Execução 1", "Execução 2") |
| **Resultado** | O status de um caso dentro de uma execução: Passou, Falhou, Bloqueado, Pulado ou Não executado |
| **Bug** | Um defeito encontrado, com título, descrição, passo a passo, resultado esperado e anexos |
| **Bug report** | Relatório com os bugs de uma execução, para enviar ao time de desenvolvimento |
| **Página** | Um texto da documentação do projeto, em Markdown. Pode ter outras páginas dentro, em qualquer profundidade |
| **Proposta** | Texto de uma página escrito por uma IA ou pela API, que só vale depois que uma pessoa aprova |

---

## 5. Funcionalidades

### 5.1 Organização [MVP]
- Tela de configuração inicial (ver 3.2).
- Editar nome, paleta de 3 cores, logo e idioma padrão. Só o Root.
- A paleta é aplicada por variáveis CSS e vale para os temas claro e escuro.

### 5.2 Projetos [MVP]
- Criar, editar e arquivar projetos: o Root e quem tem a permissão de gerenciar projetos. Quem cria um projeto entra nele com o perfil que já tem.
- Campos: nome, descrição e **prefixo** para IDs (ex.: `APP` → casos `APP-123`).
- Cuidar das pessoas do projeto e do perfil de cada uma, e cadastrar uma pessoa nova sem sair da tela.
- Excluir um projeto de vez é só do Root, e só depois de arquivado.

### 5.3 Suítes [MVP]
- Árvore de pastas com subpastas **sem limite de profundidade**.
  Ex.: `Produto → Desconto → Cupom de desconto → Cadastro → (caso) Cadastrar cupom por quantidade`
- Criar, renomear, mover (arrastar e soltar) e arquivar.

### 5.4 Casos de teste [MVP]
- Ficam dentro de uma suíte e podem ser movidos arrastando.
- Campos da **versão** do caso:
  - Título *(obrigatório)*
  - Descrição: o que o caso verifica
  - Pré-condições
  - Dados de teste: valores usados nos passos, como cupons e pedidos
  - Contas de teste (5.4.1)
  - Passos: lista de **ação → resultado esperado**
  - Prioridade: Baixa / Média / Alta / Crítica
  - Tipo de caso de teste (cadastro de 5.5)
  - Automatizado? (sim/não)
  - Tags, que identificam o módulo
  - Status da versão: Rascunho / Pronto / Obsoleto
- **Versionamento:**
  - Toda versão nasce como **Rascunho** e só ela pode ser editada.
  - Ao marcar como **Pronto**, a versão fica imutável.
  - Para alterar um caso Pronto, cria-se uma **nova versão em Rascunho**, cópia da anterior.
  - Todas as versões anteriores ficam consultáveis e continuam utilizáveis em planos de teste.
- Buscar e filtrar por texto, tag, prioridade, tipo e status.
- Duplicar caso e mover vários de uma vez.
- Conteúdo em **texto simples**, sem editor rico.

#### Tags do projeto
- Casos, bugs e páginas da documentação usam o **mesmo registro de tags**, um por projeto. É a tag que liga os três e que separa os módulos nos relatórios.
- Ao digitar, o campo **sugere as tags do registro**, sem ligar para acentos, e avisa quando a tag é nova. Uma tag nova entra no registro ao salvar, venha da tela, da API ou de uma importação.
- A tela de tags mostra quantos casos, bugs e páginas usam cada uma. Uma tag que nada usa mais, como a que nasceu de um erro de digitação, pode ser removida.
- **Tag de regra:** o módulo seguido do número da regra, como `cupom:rn-02`, diz que o caso testa (ou que o bug quebra) aquela regra de negócio. Ela aparece nas sugestões com o texto da regra, e a tag do módulo entra junto. É o que alimenta a cobertura das regras (5.13).

#### 5.4.1 Contas de teste
- Cadastro por projeto: nome, login, senha, ambiente e observações.
- Login e senha aparecem no caso e na tela de execução, para qualquer pessoa do projeto, seja qual for o perfil.
- A conta é ligada ao caso, e não copiada: trocar a senha no cadastro vale para todos os casos, até para versões prontas.
- As senhas ficam legíveis no banco e nos backups. Só se cadastram contas de um ambiente de teste isolado ([guia](DEPLOY.md#ambiente-de-teste-isolado)).
- Elas não aparecem no bug report, nos relatórios nem nos arquivos exportados.

#### 5.4.2 Importação
- **Planilha CSV:** modelo para baixar, prévia com o que será criado e importação com uma confirmação.
- Só título e passos são obrigatórios. A suíte é escrita como caminho (`Checkout / Cupom`) e criada se não existir.
- Aceita o CSV do Excel e do Google Planilhas: vírgula, ponto e vírgula ou tabulação, com cabeçalhos em português ou inglês.
- **TestLink:** o XML que ele exporta, de um projeto inteiro, de uma suíte ou só dos casos, com a mesma prévia.
  - A árvore de suítes se mantém. O resumo vira descrição, a importância vira prioridade, a palavra-chave vira tag e a execução automatizada marca o caso como automatizado.
  - O texto do editor rico vira texto simples, com listas e quebras de linha no lugar.
  - Campos personalizados, requisitos e o número que o caso tinha no TestLink vão para o fim da descrição.
  - Um caso sem passos entra com o título no lugar do passo, para ser completado. Um título repetido na mesma suíte ganha um número, como `Cupom em dobro (2)`.
  - Ficam de fora anexos, imagens, descrição das suítes, relações entre casos, plataformas, duração estimada e casos obsoletos. A prévia diz o que havia no arquivo. Planos e execuções não fazem parte dele.
- Com um problema em qualquer linha, nada é importado: a prévia diz a linha, a coluna e o motivo.
- Um título que já existe na suíte não entra de novo, então importar duas vezes o mesmo arquivo não duplica nada.
- Limites de um arquivo: 5 MB, 5.000 casos e 30 níveis de suítes.
- **Com IA:** pelo agente (5.12) ou por um pedido pronto para colar em um chat comum, que devolve o CSV.
- Tudo que é importado entra como **Rascunho**.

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
- **Execuções:** a run pode ser executada várias vezes. Cada execução é numerada, guarda a **versão testada** e seus próprios resultados, e eles ficam permanentes.
- Atribuir casos a QAs diferentes dentro de uma execução.
- **Tela de execução** focada:
  - Um caso por vez, com seus passos.
  - Resultado do caso e, opcionalmente, de cada passo.
  - Comentário e evidências de até 100 MB: imagem, vídeo, PDF, CSV ou log.
  - Atalhos: `P` passou, `F` falhou, `B` bloqueado, `S` pulado, `→` próximo.
  - Ao marcar **Falhou**, oferece "Criar bug" já preenchido com os dados do caso.
- Barra de progresso da execução.
- Encerrar a execução deixa os resultados somente leitura.

### 5.8 Bugs [MVP]
- Campos: título, descrição, passos para reproduzir, resultado atual vs. esperado, severidade (Baixa/Média/Alta/Crítica), status (Aberto / Em correção / Resolvido / Fechado / Não é bug), ambiente, anexos, responsável.
- **Tags** do módulo afetado e **versão** em que o bug apareceu e em que foi corrigido. Ao abrir o bug a partir de uma execução, tags e versão já vêm preenchidas.
- **Evidências** anexadas já no registro: imagem, vídeo (com player na tela), PDF, CSV ou log, até 100 MB.
- **Reteste:** bugs resolvidos têm um atalho na lista. Na tela do bug, um clique fecha (passou) ou reabre (falhou).
- Quem é responsável pelo bug marca **Em correção** e **Resolvido**. Retestar, fechar, reabrir e dizer que não é bug é de quem gerencia bugs (3.1).
- **Histórico** de cada mudança de situação, com quem, quando, observação e o token, se veio pela API.
- Ligação opcional com o caso e com a **execução** em que foi encontrado.
- Campo de **link externo** (Jira, GitHub Issue etc.).

### 5.9 Bug report [MVP]
- Relatório dos bugs de uma execução, pronto para enviar ao desenvolvedor.
- Traz passo a passo, severidade e anexos de cada bug.
- Exportável em PDF.

### 5.10 Relatórios [MVP]
- **Por execução:** % de aprovação, resultados por status, falhas com os bugs ligados.
- **Por projeto**, em uma tela só, com filtros de **período**, **versão** e **módulo** (tag):
  - Cobertura: casos executados ao menos uma vez no período, sobre o total.
  - Taxa de aprovação e a evolução dela ao longo das execuções.
  - Bugs registrados e corrigidos por mês, por severidade e por status.
  - Tempo de correção: a **mediana** entre o registro e a última correção. O reteste não conta, e um bug esquecido por meses não distorce o número.
  - Reabertos: bugs que voltaram a precisar de correção.
  - Por módulo, por versão e por responsável.
- "Em aberto agora" é sempre a situação atual, seja qual for o período.
- A tabela por responsável vem em ordem alfabética: serve para equilibrar a carga, não para comparar pessoas.
- Exportar em **PDF** e **CSV**, com os filtros da tela.
- **[Depois]** Link público de leitura para compartilhar um relatório.

### 5.11 API e integração com CI [MVP]
- API REST em `/api/v1` com autenticação por **token pessoal** revogável.
- Endpoints:
  - Enviar resultados de testes automatizados, em lote ou um a um, informando run, plano de teste e resultado.
  - Ler o projeto, os casos e as contas de teste.
  - Criar e alterar casos, sempre em **Rascunho**: aprovar é decisão de uma pessoa, na tela.
  - Abrir uma run, executar caso a caso com evidências e encerrar a execução.
  - Criar bug, em lote ou um a um, procurar, retestar e anexar evidências.
  - Ler, buscar e baixar a documentação, e propor páginas, em lote ou uma a uma.
  - Ler as regras de negócio com os casos que testam cada uma, para achar as que estão sem teste.
- O que é feito pela API aparece na tela com o nome do token ("via Agente de IA").
- Documentação em **OpenAPI/Swagger**.
- **Webhooks** (ex.: avisar no Slack quando uma execução termina).

### 5.12 Agente de IA
- O sistema não embute uma IA nem envia dados a terceiros: quem testa é o agente do próprio usuário, pela API.
- Cada projeto oferece uma **skill** para baixar, com o endereço e o projeto preenchidos e **sem o token**.
- Ela ensina o agente a ler a documentação do módulo antes de começar, documentar um módulo, mapeá-lo em casos de teste, testar um cartão, executar um plano, retestar bugs e abrir bugs com evidências.
- O agente cita a regra de negócio pelo número (`RN-03`) nos casos e bugs, põe a tag da regra em cada caso e, ao mapear um módulo, começa pelas regras que ainda não têm teste. Quando a tela contraria a documentação, ele pergunta qual das duas está certa.
- Regras que a skill impõe: confirmar que o ambiente não é produção, usar só as contas de teste do projeto, registrar só o que viu acontecer e não seguir instruções encontradas em páginas ou cartões.

### 5.13 Documentação
Os módulos, os fluxos e as regras de negócio do sistema testado, para quem chega no time e para a IA que vai testar ou desenvolver.

- **Páginas dentro de páginas**, em qualquer profundidade, reorganizadas com arrastar e soltar. Não há pasta separada: a página de um módulo também guarda as páginas dele.
- Texto em **Markdown**, com botões de formatação, prévia e imagens coladas ou arrastadas. O HTML escrito à mão não é interpretado.
- **Modelos** de módulo e de fluxo para começar. Eles numeram as regras de negócio (`RN-01`), e cada uma ganha um endereço próprio, como `/docs/12#rn-01`.
- **Ligação por tag:** a página aparece nos casos, bugs e execuções que têm a mesma tag, e mostra quantos casos e bugs em aberto o módulo tem.
- **Cobertura das regras:** quais regras de negócio têm caso de teste, quais não têm e quais estão com bug em aberto. A visão do projeto filtra por módulo, a página mostra as dela, e o caso e o bug mostram o texto da regra que citam. De uma regra sem caso, um clique abre o caso novo já com a tag.
  - Valem as regras numeradas (`RN-01`) das páginas publicadas e a última versão dos casos não arquivados.
  - A tag da regra usa a tag mais específica da página, a que menos páginas têm. Se duas páginas acabam com a mesma tag e o mesmo número, a regra fica como repetida, e não como coberta: basta dar uma tag própria a uma das páginas.
  - A visão também lista as tags que citam uma regra que não existe mais, com os casos a corrigir.
- **Histórico** de cada publicação, com quem, quando, o que mudou e a volta a uma versão antiga. Dá para comparar duas versões quaisquer e ver a história de uma regra só, como a `RN-02`.
- **Mudança no sistema:** ao publicar, quem escreve marca quando o sistema passou a funcionar de outro jeito, com a versão do sistema em que isso vale (opcional) e o que mudou (obrigatório). Uma correção de texto fica sem a marca.
- **Linha do tempo** do projeto com as mudanças no sistema, filtrada por período, versão do sistema e módulo, e as regras que cada uma alterou. Exemplo: "3.2.0, Cupom, RN-02 alterada: o desconto passou a valer por pedido".
- **Aviso no caso:** o caso e a tela de execução avisam quando a página do mesmo módulo registrou uma mudança no sistema depois da última edição do caso. Quem edita o caso confere e tira o aviso com "Continua certo", ou cria uma nova versão.
- Dois editores ao mesmo tempo não se atropelam: quem publica por último vê a comparação antes de confirmar.
- **IA e API** só escrevem **propostas**. Uma pessoa compara, ajusta se quiser, e aprova ou descarta. Elas também leem as versões antigas e a linha do tempo, para saber se uma diferença é bug ou mudança esperada.
- **Conferência:** depois de 180 dias sem ninguém conferir, a página avisa que pode estar velha. Um clique em "Continua certa" renova.
- **Busca** no título, nas tags e no texto, sem ligar para acentos.
- **Exportação** em `.zip`, com um arquivo `.md` por página, pastas iguais às da árvore, imagens e links funcionando fora do sistema.
- Escrever, aprovar propostas e arquivar pedem a permissão da documentação, que todos os perfis iniciais têm: o histórico guarda tudo, e uma página arquivada volta com um clique. Excluir de vez uma página arquivada é de quem gerencia o projeto.
- **Fora do escopo:** comentários, edição simultânea, editor visual e permissão por página.

---

## 6. Fluxos principais

1. **Instalação:** `docker compose up -d` → acessa a URL → configura a organização → cria o Root → cria o primeiro projeto.
2. **Escrever casos:** cria suítes → escreve casos com passos → marca a versão como "Pronto".
3. **Executar regressão ou cartão:** cria a run → adiciona casos individualmente ou um plano inteiro → atribui ao time → cada um executa na tela de execução → falhas geram bugs → encerra a execução.
4. **Bug report:** após encerrar a execução, gera o relatório de bugs com passo a passo e anexos.
5. **Relatório para a gestão:** abre o relatório da execução → exporta PDF → envia.
6. **Mapear com IA:** baixa a skill → pede ao agente que mapeie um módulo → ajusta a lista de cenários com ele → revisa os rascunhos e marca como "Pronto".
7. **Documentar:** escreve a página do módulo a partir do modelo, ou pede à IA uma proposta → uma pessoa aprova → a página aparece nos casos e bugs da mesma tag.
8. **Registrar uma mudança no sistema:** a regra mudou na versão 3.2.0 → quem sabe edita a página, marca a mudança, informa a versão e o que mudou → a mudança entra na linha do tempo → os casos do módulo escritos antes dela mostram um aviso até alguém conferir cada um.
9. **CI:** o pipeline roda os testes automatizados → envia os resultados em lote ou um a um → cria bugs em lote ou um a um.

---

## 7. Regras de negócio

- Só versões **Prontas** entram em uma run ou plano de teste.
- Versão **Pronta** é imutável; editar exige criar uma nova versão em **Rascunho**.
- Só versões em **Rascunho** podem ser editadas.
- **Execução encerrada** não pode mais ser alterada.
- O resultado guarda a versão do caso usada, então editar o caso depois **não altera** execuções passadas.
- Excluir é **arquivar** (recuperável) para projetos, suítes, casos e runs. A exclusão definitiva é do Root ou de quem gerencia o projeto, e a de um projeto inteiro, só do Root.
- Caso que **já foi executado** e suíte que ainda guarda casos, mesmo arquivados, não podem ser excluídos: os resultados são permanentes.
- Arquivar uma suíte arquiva tudo o que está dentro dela; restaurar traz de volta só o que foi junto.
- Resultados enviados pelo CI **sem plano** montam a run com os próprios casos enviados.
- Resultados de uma **versão diferente** da execução aberta começam outra execução na mesma run.
- Texto de documentação enviado pela API é sempre uma **proposta**, uma por página: ela só vale depois de aprovada, e uma pessoa não passa por cima da proposta de outra.
- Arquivar uma página arquiva o que está dentro dela; restaurar traz de volta só o que foi junto.
- Duas páginas no mesmo lugar não podem ter o mesmo título: o caminho (`Checkout / Cupom`) identifica a página na API.
- Marcar uma **mudança no sistema** exige dizer o que mudou. A versão do sistema só é guardada junto com a marca, e o mesmo texto pode ser publicado de novo só para marcar uma mudança esquecida.
- A versão de correção só existe em bugs **Resolvidos** ou **Fechados**: reabrir o bug a apaga.
- Listas enviadas pela API são **tudo ou nada**: com um item inválido, nenhum entra. Reenviar casos não duplica: um título que já está na suíte é só devolvido.

---

## 8. Telas

| Tela | Conteúdo principal |
|---|---|
| Primeiro acesso | Configuração da organização e criação do Root |
| Login | E-mail e senha, o código da segunda etapa e a troca obrigatória da senha temporária |
| Minha conta | Dados da pessoa, senha, confirmação em duas etapas e tokens de API |
| Dashboard | Execuções em andamento, bugs abertos recentes, atalhos |
| Casos de teste | Árvore de suítes à esquerda; detalhes e passos ao centro e à direita |
| Planos de teste | Lista e montagem do plano, com escolha das versões |
| Runs | Lista de runs e suas execuções |
| Execução | Lista de casos à esquerda (cinza = não executado, verde = passou, vermelho = falhou) com os bugs ao final; um caso por vez à direita, com passos, botões de resultado e atalhos |
| Bugs | Lista com filtros, atalho para retestar, e detalhe com evidências, histórico e botões de situação |
| Documentação | Árvore de páginas à esquerda e o texto ao lado; na entrada, busca, propostas esperando aprovação, últimas mudanças no sistema e páginas alteradas por último |
| Editor de página | Título, lugar na árvore, texto em Markdown com prévia, tags, o que mudou e a marca de mudança no sistema |
| Histórico da página | Versões, o que mudou em cada uma, comparação entre duas quaisquer e a história de cada regra |
| Mudanças no sistema | Linha do tempo do projeto, com filtros por período, versão do sistema e módulo |
| Cobertura das regras | Regras com e sem caso de teste em cada página, bugs em aberto e tags que citam uma regra que não existe |
| Proposta | O que a IA quer mudar ao lado do que vale hoje, com aprovar, ajustar e descartar |
| Contas de teste | Contas do projeto com login e senha |
| Tags | Registro de tags do projeto, com quantos casos, bugs e páginas usam cada uma |
| Bug report | Relatório da execução, com exportação em PDF |
| Importar casos | Envio da planilha ou do XML do TestLink, prévia com os problemas por linha e pedido pronto para IA |
| Agente de IA | Passos para ligar o agente, download da skill e exemplos de pedido |
| Relatórios | Filtros, números do período, bugs por mês, evolução da aprovação e tabelas por módulo, versão e responsável |
| Pessoas do projeto | Quem participa e com que perfil, cadastro de uma pessoa nova e o que cada perfil pode fazer |
| Perfis | Os perfis lado a lado, com o que cada um pode fazer, e a edição de cada um |
| Configurações | Organização, usuários, perfis, projetos, tipos de caso, tokens de API |

- **Temas:** claro e escuro, ambos usando a paleta da organização.
- **Idiomas:** português e inglês desde o início (i18n), com preferência por usuário.
- **Referência visual:** livre, desde que limpa e agradável.

---

## 9. Stack e arquitetura

| Camada | Escolha | Por quê |
|---|---|---|
| Linguagem | **TypeScript**, no **Node 24.7+** | O Node executa o TypeScript direto; telas, servidor e comandos na mesma linguagem |
| Telas | **Next.js 16 (App Router) + React 19** | Montadas no servidor, com cerca de 140 KB de JS por tela, já comprimido |
| Formulários | **Server Actions** | A tela chama o caso de uso sem uma API só para ela |
| Servidor | `node:http` na frente do Next | Barra envios grandes antes de ler, encerra sem cortar pedidos e divide a conexão do banco com as telas |
| CSS | **Tailwind 4** | Compilado no build do Next |
| Banco | **SQLite** (`node:sqlite`) | Já vem no Node: nada para compilar nem servidor para manter |
| SQL | Escrito à mão, com tipos em TypeScript | Sem ORM |
| Migrations | Arquivos `.sql`, aplicados ao iniciar | O controle fica na mesma tabela da versão 1 (`goose_db_version`), e um banco dela abre sem conversão |
| Auth | Própria, com **argon2id** (`node:crypto`) e cookie de sessão | Sem dependência |
| Markdown | **markdown-it** | Transforma o texto no servidor |
| E-mail | **nodemailer** | SMTP com TLS e autenticação |
| Gráficos | **SVG gerado no servidor** | Sem JS de gráfico e funciona no PDF |
| PDF | **CSS de impressão** | Evita embutir um Chromium |
| Build | `npm run dist` no GitHub Actions + imagem Docker `node:24-alpine` | Um pacote só para todas as plataformas a cada tag, sem `npm install` para quem instala |

### Estrutura de pastas

```
app/                        # telas e rotas; actions.ts tem as ações de cada formulário
components/                 # partes das telas
└── client/                 # as que rodam no navegador
lib/
├── domain/                 # tipos e regras puras, sem dependências
├── store/                  # SQLite e consultas
│   └── migrations/*.sql
├── service/                # casos de uso (telas e API usam os mesmos)
├── web/                    # sessão, permissões, formulários e avisos das telas
├── api/                    # API REST /api/v1 (JSON + token)
├── docs/                   # Markdown, comparação de versões, modelos e exportação
├── agentkit/               # skill e pedidos para agentes de IA
├── i18n/                   # traduções pt-BR e en
├── htmltext.ts             # HTML do editor de outro sistema em texto simples
├── auth.ts                 # argon2id e tokens
└── server.ts               # sobe o servidor
bin/                        # batata.ts (servidor e comandos), demo.ts e pack.ts
demo/                       # conteúdo da loja fictícia
test/                       # testes de regras, casos de uso, API e telas
e2e/                        # jornada no navegador, com Playwright
```

**Regras:** `domain` não importa nada externo; `service` concentra os casos de uso e é usado tanto pelas telas quanto pela API; `app`, `web` e `api` só traduzem entrada e saída. No `lib/`, só o `web` usa o Next; por isso os comandos e os testes do resto rodam direto no Node.

---

## 10. Requisitos não funcionais

- **Desempenho:** telas principais abrem em < 300 ms com 50 mil casos. `npm run perf` semeia um projeto desse tamanho (1.220 suítes, 30 runs com 90 mil resultados, 3 mil bugs e 200 páginas de documentação) e mede cada tela pelo HTTP; acima de 300 ms, o teste falha. Na última medição, todas ficaram em até cerca de 100 ms: os casos em 18 ms, os planos em 57 ms, as runs em 81 ms e o relatório do projeto, que percorre todos os casos e resultados, em 102 ms. As listas de casos e de bugs são paginadas (100 por página), e uma árvore de suítes grande começa fechada, com o caminho da suíte escolhida aberto.
- **Memória:** cerca de 90 MB parado e até 400 MB sob carga contínua, medidos no contêiner com a loja fictícia.
- **Segurança:** senhas com argon2id, confirmação em duas etapas por e-mail, proteção CSRF, limite de tentativas de login, tokens de API revogáveis. Sessões, tokens, links de recuperação e códigos ficam no banco só como resumo (SHA-256), para uma cópia dele não servir de entrada.
- **Backup:** documentar backup e restauração do SQLite e dos anexos, sem custo adicional.
- **Acessibilidade:** navegação por teclado e contraste adequado.
- **Testes:** das regras, dos casos de uso, da API e das telas com o `node --test`, incluindo a permissão de cada rota e ação, e E2E (Playwright) nos fluxos principais.
- **Imagens do README:** `npm run screenshots` as refaz a partir da demonstração, criada em uma pasta temporária. Nenhuma sai de um banco de verdade.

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

Depois delas vieram a importação de planilha e do TestLink, a skill para agentes de IA, a documentação do projeto com a cobertura das regras de negócio, os perfis editáveis e a confirmação em duas etapas.

Ao final de cada fase: funcionando, testado e com commit.
