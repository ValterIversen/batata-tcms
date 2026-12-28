import assert from 'node:assert/strict';
import { test } from 'node:test';

import { unzipSync } from 'fflate';

import { exportDocs } from '../../lib/docs/index.ts';
import {
  changedAfter, docPaths, docReviewAfter, flattenDocs, isPublished, isStale, maxDocBody, maxSystemVersion, ruleStatement, suggestedTag,
  type RuleCoverage, type User,
} from '../../lib/domain/index.ts';
import { FileStorage } from '../../lib/files.ts';
import * as service from '../../lib/service/index.ts';
import { bugInput, caseInput, fails, newMember, newProject, newViewer, tempDir, upload, withSuite } from '../helpers.ts';

const hour = 60 * 60 * 1000;
const docInput = (title: string, body: string, extra: Partial<service.DocInput> = {}): service.DocInput =>
  ({ title, body, tags: 'cupom, checkout', ...extra });

// tree lista os caminhos da árvore, na ordem da tela.
function tree(app: service.App, actor: User, projectId: number, archived = false): string[] {
  const paths = docPaths(service.listDocs(app, actor, projectId, { archived }));
  return flattenDocs(service.docTree(app, actor, projectId, archived)).map((node) => paths.get(node.page.id)!);
}

test('a página tem versões, e quem salva depois é avisado', async () => {
  const { app, root, project } = await withSuite();
  // O desenvolvedor entra como Leitor e também escreve.
  const viewer = await newViewer(app, root, project.id);
  const outsider = await newMember(app, root, 'Fora', 'fora@batata.test');
  await fails(() => service.createDoc(app, outsider, project.id, docInput('Cupom', 'x')), 'forbidden');
  await fails(() => service.createDoc(app, root, project.id, docInput(' ', 'á'.repeat(maxDocBody + 1))), {
    title: 'err.required', body: 'err.doc_too_long',
  });
  const id = service.createDoc(app, viewer, project.id, docInput('Cupom', '# Cupom\r\n\r\nRN-01 Até 30%\r\n'));
  assert.partialDeepStrictEqual(service.getDoc(app, root, project.id, id), {
    version: 1, body: 'RN-01 Até 30%', authorName: 'Dev Leitor', tags: ['checkout', 'cupom'],
  });
  await fails(() => service.createDoc(app, root, project.id, docInput('cupôm', 'outra')), { title: 'err.doc_title_taken' });

  service.updateDoc(app, root, project.id, id, docInput('Cupom', 'RN-01 Até 40%', { base: 1, note: 'Novo teto' }));
  await fails(() => service.updateDoc(app, viewer, project.id, id, docInput('Cupom', 'RN-01 Até 50%', { base: 1 })), { base: 'err.doc_changed' });
  // Salvar sem mudar nada não cria versão.
  service.updateDoc(app, viewer, project.id, id, docInput('Cupom', 'RN-01 Até 40%', { base: 2 }));
  service.restoreDocVersion(app, root, project.id, id, 1, 'Versão 1 de volta');
  const { page, versions } = service.docHistory(app, viewer, project.id, id);
  assert.equal(page.body, 'RN-01 Até 30%');
  assert.deepEqual(versions.map((version) => version.note), ['Versão 1 de volta', 'Novo teto', '']);
  await fails(() => service.restoreDocVersion(app, root, project.id, id, 9, ''), 'not_found');
  await fails(() => service.getDoc(app, root, newProject(app, root, 'WEB').id, id), 'not_found');
});

test('mover, ordenar, arquivar e excluir páginas', async () => {
  const { app, root, project, clock } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  const create = (title: string, parentId: number | null = null) => service.createDoc(app, root, project.id, docInput(title, `Texto de ${title}`, { parentId }));
  const now = () => tree(app, root, project.id);
  const checkout = create('Checkout');
  const coupon = create('Cupom', checkout);
  const freight = create('Frete', checkout);
  const expired = create('Vencido', coupon);
  const login = create('Login');
  assert.deepEqual(now(), ['Checkout', 'Checkout / Cupom', 'Checkout / Cupom / Vencido', 'Checkout / Frete', 'Login']);
  await fails(() => service.moveDoc(app, root, project.id, checkout, expired), { parent_id: 'err.doc_cycle' });
  await fails(() => service.moveDoc(app, root, project.id, login, 999), { parent_id: 'err.not_found' });

  service.shiftDoc(app, viewer, project.id, login, false);
  service.shiftDoc(app, viewer, project.id, login, false); // já é a primeira
  service.shiftDoc(app, viewer, project.id, coupon, true);
  service.moveDoc(app, viewer, project.id, expired, null);
  assert.deepEqual(now(), ['Login', 'Checkout', 'Checkout / Frete', 'Checkout / Cupom', 'Vencido']);

  // Quem só acompanha, sem escrever na documentação, não arrasta nem arquiva.
  const watcher = await newMember(app, root, 'Só acompanha', 'acompanha@batata.test');
  service.setProjectMember(app, root, project.id, watcher.id, service.saveProfile(app, root, 0, 'Só acompanha', []).id);
  await fails(() => service.setDocArchived(app, watcher, project.id, checkout, true), 'forbidden');
  await fails(() => service.moveDoc(app, watcher, project.id, login, checkout), 'forbidden');

  // Arquivar leva as de dentro; a que já estava arquivada não volta junto.
  clock.now = new Date(Date.UTC(2026, 11, 21, 12));
  service.setDocArchived(app, root, project.id, freight, true);
  clock.now = new Date(Date.UTC(2026, 11, 21, 12, 1));
  service.setDocArchived(app, root, project.id, checkout, true);
  assert.deepEqual(now(), ['Login', 'Vencido']);
  await fails(() => service.setDocArchived(app, root, project.id, coupon, false), { doc: 'err.doc_parent_archived' });
  await fails(() => service.updateDoc(app, root, project.id, coupon, docInput('Cupom', 'x')), { doc: 'err.doc_archived' });

  // Enquanto isso, alguém criou outra com o mesmo nome.
  const replacement = create('checkout');
  await fails(() => service.setDocArchived(app, root, project.id, checkout, false), { title: 'err.doc_title_taken' });
  service.setDocArchived(app, root, project.id, replacement, true);
  service.setDocArchived(app, root, project.id, checkout, false);
  assert.deepEqual(now(), ['Login', 'Checkout', 'Checkout / Cupom', 'Vencido']);

  await fails(() => service.deleteDoc(app, root, project.id, login), { doc: 'err.archive_first' });
  service.setDocArchived(app, root, project.id, checkout, true);
  await fails(() => service.deleteDoc(app, viewer, project.id, checkout), 'forbidden');
  service.deleteDoc(app, root, project.id, checkout);
  assert.deepEqual(tree(app, root, project.id, true), ['checkout']);
});

test('a proposta só vale depois que uma pessoa aprova', async () => {
  const { app, root, project } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  const agent = { ...viewer, via: 'Agente' };
  const propose = (actor: User, ...drafts: service.DocDraft[]) => service.proposeDocs(app, actor, project.id, drafts);
  await fails(() => propose(agent, { path: 'Login', body: 'certo' }, { path: ' / ', body: ' ' }), {
    'docs[1].path': 'err.required', 'docs[1].body': 'err.required',
  });
  assert.deepEqual(tree(app, root, project.id), []);

  const tags = ['Cupom'];
  const [result] = propose(agent, { path: 'Loja/Checkout / Cupom', body: 'RN-01 Até 30%', tags, note: 'Li a tela' });
  const { id } = result.page;
  assert.deepEqual([result.path, result.unchanged, result.page.title], ['Loja / Checkout / Cupom', false, 'Cupom']);
  // Antes da aprovação, nada disso vale como documentação.
  assert.equal(service.searchDocs(app, root, project.id, '30%').length, 0);
  assert.equal(service.docsForTags(app, root, project.id, ['cupom']).pages.length, 0);
  assert.equal(service.docHistory(app, root, project.id, id).versions.length, 0);

  // Mandar de novo troca a proposta, e a aprovação da antiga é recusada.
  const { proposal: first } = service.docProposal(app, root, project.id, id);
  propose(agent, { path: 'loja / checkout / CUPOM', body: 'RN-01 Até 40%', tags });
  await fails(() => service.approveDoc(app, root, project.id, id, first.id), { proposal: 'err.doc_proposal_changed' });
  // A de outra pessoa não é atropelada.
  await fails(() => propose({ ...root, via: 'Pipeline' }, { path: 'Loja / Checkout / Cupom', body: 'Outro texto' }), { path: 'err.doc_pending' });

  const waiting = service.docProposals(app, root, project.id);
  assert.deepEqual(waiting.map((item) => [item.body, item.via]), [['RN-01 Até 40%', 'Agente']]);
  service.approveDoc(app, root, project.id, id, waiting[0].id);
  const { page, versions } = service.docHistory(app, root, project.id, id);
  assert.partialDeepStrictEqual(page, { version: 1, pending: false, authorName: viewer.name, via: 'Agente', reviewedBy: root.name });
  assert.equal(versions[0].approvedBy, root.name);
  assert.ok(service.listDocs(app, root, project.id).every(isPublished), 'as pastas do caminho foram publicadas junto');
  // Texto igual ao publicado não vira proposta.
  assert.ok(propose(agent, { path: 'Loja / Checkout / Cupom', body: '# Cupom\n\nRN-01 Até 40%\n' })[0].unchanged);
});

test('a proposta pode ser corrigida ou descartada', async () => {
  const { app, root, project } = await withSuite();
  const propose = (path: string, body: string) => {
    const [{ page }] = service.proposeDocs(app, { ...root, via: 'Agente' }, project.id, [{ path, body }]);
    return service.docProposal(app, root, project.id, page.id);
  };
  // Descartar leva embora as páginas que só existiam pela proposta.
  const wrong = propose('Loja / Checkout / Cupom', 'Errado');
  service.discardDoc(app, root, project.id, wrong.page.id, wrong.proposal.id);
  assert.deepEqual(tree(app, root, project.id), []);

  // A pessoa corrige antes de publicar: vale o texto dela.
  const almost = propose('Loja / Cupom', 'Quase certo');
  const { id, parentId } = almost.page;
  service.updateDoc(app, root, project.id, id, { parentId, title: 'Cupom', body: 'Certo', proposalId: almost.proposal.id });
  const { page, versions } = service.docHistory(app, root, project.id, id);
  assert.deepEqual([page.body, page.via, page.pending, versions.length], ['Certo', '', false, 1]);

  // Descartar uma proposta sobre uma página que já existe deixa a página.
  const other = propose('Loja / Cupom', 'Outra coisa');
  service.discardDoc(app, root, project.id, id, other.proposal.id);
  assert.deepEqual(tree(app, root, project.id), ['Loja', 'Loja / Cupom']);
  await fails(() => service.updateDoc(app, root, project.id, id, { parentId, title: 'Cupom', body: 'x', base: 1, proposalId: other.proposal.id }), {
    proposal: 'err.doc_proposal_changed',
  });
});

test('busca, uso das tags e revisão', async () => {
  const { app, root, project, suite, clock } = await withSuite();
  clock.now = new Date(Date.UTC(2026, 0, 10, 12));
  const body = `${'Introdução comprida. '.repeat(20)}O **crédito** da negociação expira em 7 dias, veja o [prazo](/projects/1/docs/9). ${'Fim comprido. '.repeat(20)}`;
  const coupon = service.createDoc(app, root, project.id, docInput('Cupom', body));
  service.createDoc(app, root, project.id, { title: 'Negociação', body: 'Regras de crédito' });
  const matches = service.searchDocs(app, root, project.id, 'negociacao CREDITO');
  assert.deepEqual(matches.map((match) => match.page.title), ['Negociação', 'Cupom']);
  assert.match(matches[1].snippet, /^…comprida\. .*O crédito da negociação expira em 7 dias, veja o prazo\..*…$/);
  assert.equal(service.searchDocs(app, root, project.id, '', 'cupom').length, 1);
  assert.equal(service.searchDocs(app, root, project.id, 'inexistente').length, 0);

  service.createCase(app, root, project.id, suite.id, caseInput('Aplicar cupom'));
  service.createBug(app, root, project.id, bugInput('Cupom vencido', { tags: 'cupom' }));
  assert.deepEqual(service.docTagUsage(app, root, project.id, ['checkout', 'cupom']), [
    { tag: 'checkout', cases: 0, openBugs: 0 }, { tag: 'cupom', cases: 1, openBugs: 1 },
  ]);

  clock.now = new Date(clock.now.getTime() + docReviewAfter + hour);
  assert.ok(isStale(service.getDoc(app, root, project.id, coupon), clock.now));
  service.reviewDoc(app, root, project.id, coupon);
  const page = service.getDoc(app, root, project.id, coupon);
  assert.ok(!isStale(page, clock.now) && page.version === 1);
});

test('exportar leva as imagens, e excluir o projeto as apaga', async () => {
  const { app, root, project } = await withSuite();
  app.files = new FileStorage(tempDir());
  const outsider = await newMember(app, root, 'Fora', 'fora@batata.test');
  await fails(() => service.attachToDocs(app, outsider, project.id, upload('tela.png')), 'forbidden');
  const image = await service.attachToDocs(app, root, project.id, upload('tela.png', 'imagem'));
  await fails(() => service.openAttachment(app, outsider, image.id), 'forbidden');
  service.createDoc(app, root, project.id, docInput('Cupom', `![Tela](/attachments/${image.id}) ![Sumiu](/attachments/99)`));
  service.proposeDocs(app, root, project.id, [{ path: 'Rascunho', body: 'x' }]);
  const zip = await new Response(exportDocs(service.docExport(app, root, project.id, 'Documentação'))).bytes();
  const files = unzipSync(zip);
  assert.deepEqual(Object.keys(files), ['cupom.md', `anexos/${image.id}-tela.png`, 'README.md']);
  assert.match(Buffer.from(files['cupom.md']).toString(), /!\[Tela\]\(anexos\/1-tela\.png\) !\[Sumiu\]\(\/attachments\/99\)/);

  service.setProjectArchived(app, root, project.id, true);
  service.deleteProject(app, root, project.id);
  await fails(() => service.openAttachment(app, root, image.id), 'not_found');
});

// A documentação separa a mudança no sistema da correção de texto, e a linha do tempo
// junta as mudanças do projeto com as regras que cada uma alterou.
test('linha do tempo das mudanças no sistema', async () => {
  const { app, root, project, clock } = await withSuite();
  clock.now = new Date(2026, 2, 1, 10);
  const tomorrow = () => { clock.now = new Date(clock.now!.getTime() + 24 * hour); };
  const agent = { ...(await newViewer(app, root, project.id)), via: 'Agente' };
  const coupon = service.createDoc(app, root, project.id, { title: 'Cupom', tags: 'cupom', body: '- **RN-01** Até 30%.\n- **RN-02** Um cupom por cliente.' });

  // Correção de texto: a versão do sistema não tem sentido sem mudança.
  tomorrow();
  service.updateDoc(app, root, project.id, coupon, {
    title: 'Cupom', tags: 'cupom', base: 1, systemVersion: '3.1.0', body: '- **RN-01** Até 30% do total.\n- **RN-02** Um cupom por cliente.',
  });
  const change: service.DocInput = { title: 'Cupom', tags: 'cupom', base: 2, behavior: true, body: '- **RN-01** Até 30% do total.\n- **RN-02** Um cupom por pedido.' };
  await fails(() => service.updateDoc(app, root, project.id, coupon, { ...change, systemVersion: '9'.repeat(maxSystemVersion + 1) }), {
    note: 'err.doc_change_note', system_version: 'err.doc_system_version_long',
  });
  tomorrow();
  const changedAt = clock.now;
  service.updateDoc(app, root, project.id, coupon, { ...change, note: 'O cupom passou a valer por pedido', systemVersion: ' 3.2.0 ' });

  const { page, versions } = service.docHistory(app, root, project.id, coupon);
  assert.deepEqual(versions.map((version) => [version.behavior, version.systemVersion]), [[true, '3.2.0'], [false, ''], [false, '']]);
  assert.deepEqual(page.lastChange, { number: 3, systemVersion: '3.2.0', at: changedAt });
  // O caso escrito antes da mudança pode ter ficado para trás; o de depois, não.
  assert.ok(changedAfter(page.lastChange, new Date(changedAt.getTime() - hour)));
  assert.ok(!changedAfter(page.lastChange, new Date(changedAt.getTime() + hour)));
  assert.ok(!changedAfter(page.lastChange, null));
  assert.equal(service.docsForTags(app, root, project.id, ['cupom']).pages[0].lastChange!.number, 3);

  // Quem esqueceu de marcar publica o mesmo texto de novo, agora como mudança.
  const freight = service.createDoc(app, root, project.id, { title: 'Frete', tags: 'frete', body: 'RN-01 Grátis acima de 200.' });
  tomorrow();
  service.updateDoc(app, root, project.id, freight, {
    title: 'Frete', tags: 'frete', base: 1, behavior: true, note: 'Frete grátis chegou na 3.3.0', systemVersion: '3.3.0', body: 'RN-01 Grátis acima de 200.',
  });
  // Página arquivada sai da linha do tempo.
  const old = service.createDoc(app, root, project.id, { title: 'Antigo', behavior: true, note: 'Módulo novo', body: 'RN-01 x' });
  service.setDocArchived(app, root, project.id, old, true);

  // A proposta da IA também pode registrar uma mudança, e ela vale ao aprovar.
  const draft = { path: 'Frete', body: 'RN-01 Grátis acima de 150.', behavior: true };
  await fails(() => service.proposeDocs(app, agent, project.id, [draft]), { note: 'err.doc_change_note' });
  tomorrow();
  service.proposeDocs(app, agent, project.id, [{ ...draft, systemVersion: '3.4.0', note: 'Limite do frete grátis caiu' }]);
  service.approveDoc(app, root, project.id, freight, service.docProposal(app, root, project.id, freight).proposal.id);

  const timeline = service.docChanges(app, root, project.id).map(({ version, rules }) =>
    `${version.systemVersion}: ${version.note} [${rules.map((rule) => `${rule.code} ${rule.kind}`).join(', ')}]`);
  assert.deepEqual(timeline, [
    '3.4.0: Limite do frete grátis caiu [RN-01 changed]',
    '3.3.0: Frete grátis chegou na 3.3.0 []',
    '3.2.0: O cupom passou a valer por pedido [RN-02 changed]',
  ]);
  for (const filter of [{ systemVersion: '3.2.0' }, { tag: 'cupom' }, { from: changedAt, to: changedAt }]) {
    assert.deepEqual(service.docChanges(app, root, project.id, filter).map((item) => item.version.pageId), [coupon]);
  }
  const suggested = service.listVersions(app, root, project.id);
  assert.ok(suggested.includes('3.2.0') && !suggested.includes('3.1.0'));
});

// lines escreve cada regra em uma linha: a tag, os casos que a testam e os bugs em
// aberto.
const lines = (rules: RuleCoverage[]): string[] =>
  rules.map((rule) => [`${suggestedTag(rule)} =`, ...rule.cases.map((item) => item.title), '!'.repeat(rule.openBugs)].filter(Boolean).join(' '));

test('a cobertura das regras acompanha casos, bugs e texto', async () => {
  const { app, root, project, suite } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  const outsider = await newMember(app, root, 'Fora', 'fora@batata.test');
  const parentId = service.createDoc(app, root, project.id, { title: 'Checkout', tags: 'checkout', body: 'RN-01 Aceita Pix.' });
  const coupon = service.createDoc(app, root, project.id, {
    title: 'Cupom', tags: 'checkout, cupom', parentId, body: '- **RN-01** Um por pedido.\n- **RN-02** Vencido é recusado.',
  });
  const newCase = (title: string, tags: string) => service.createCase(app, root, project.id, suite.id, caseInput(title, { tags }));
  const overview = () => lines(service.ruleCoverage(app, viewer, project.id).rules);
  const onPage = () => lines(service.docRules(app, viewer, service.getDoc(app, viewer, project.id, coupon)));

  assert.deepEqual(overview(), ['checkout:rn-01 =', 'cupom:rn-01 =', 'cupom:rn-02 =']);
  const { case: expired, version } = newCase('vencido', 'cupom:rn-02');
  newCase('pix', 'checkout:rn-01');
  assert.deepEqual(version.tags, ['cupom', 'cupom:rn-02'], 'a regra traz o módulo junto');
  assert.deepEqual(overview(), ['checkout:rn-01 = pix', 'cupom:rn-01 =', 'cupom:rn-02 = vencido']);
  assert.deepEqual(onPage(), ['cupom:rn-01 =', 'cupom:rn-02 = vencido']);

  const bug = service.createBug(app, root, project.id, { title: 'Aceita dois', severity: 'high', status: 'open', tags: 'cupom:rn-01' });
  assert.deepEqual(onPage(), ['cupom:rn-01 = !', 'cupom:rn-02 = vencido']);
  service.changeBugStatus(app, root, bug.id, 'resolved', '3.2.1');
  assert.deepEqual(onPage(), ['cupom:rn-01 =', 'cupom:rn-02 = vencido']);

  // Vale a última versão do caso, e caso arquivado não testa nada.
  service.markVersionReady(app, root, expired.id, version.id);
  const draft = service.newDraftFrom(app, root, expired.id, version.id);
  service.updateCaseVersion(app, root, expired.id, draft.id, caseInput('vencido', { tags: 'cupom:rn-01' }));
  assert.deepEqual(onPage(), ['cupom:rn-01 = vencido', 'cupom:rn-02 =']);
  service.setCaseArchived(app, root, expired.id, true);
  assert.deepEqual(onPage(), ['cupom:rn-01 =', 'cupom:rn-02 =']);
  service.setCaseArchived(app, root, expired.id, false);

  // Uma proposta não muda a conta. Aprovada, a regra que saiu do texto deixa o caso
  // sem regra.
  service.proposeDocs(app, viewer, project.id, [{
    path: 'Checkout / Cupom', body: 'RN-02 Vencido é recusado.\n\nRN-03 Vale para o frete.', tags: ['checkout', 'cupom'],
  }]);
  assert.deepEqual(overview(), ['checkout:rn-01 = pix', 'cupom:rn-01 = vencido', 'cupom:rn-02 =']);
  assert.deepEqual(service.ruleCoverage(app, root, project.id).unknown, []);
  service.approveDoc(app, root, project.id, coupon, service.docProposal(app, root, project.id, coupon).proposal.id);
  assert.deepEqual(overview(), ['checkout:rn-01 = pix', 'cupom:rn-02 =', 'cupom:rn-03 =']);
  const { unknown } = service.ruleCoverage(app, root, project.id);
  assert.deepEqual(unknown.map((item) => [item.tag, item.cases.map((ref) => ref.id)]), [['cupom:rn-01', [expired.id]]]);

  service.setDocArchived(app, root, project.id, coupon, true);
  assert.deepEqual(overview(), ['checkout:rn-01 = pix']);
  assert.deepEqual(onPage(), []);
  await fails(() => service.ruleCoverage(app, outsider, project.id), 'forbidden');
});

test('tags de regra nas sugestões, na documentação e nos relatórios', async () => {
  const { app, root, project, suite } = await withSuite();
  const page = service.createDoc(app, root, project.id, {
    title: 'Cupom', tags: 'cupom, cupom:rn-01', body: `- RN-01: Um por pedido.\n- RN-02 ${'palavra '.repeat(40)}`,
  });
  service.createDoc(app, root, project.id, { title: 'Sem tag', body: 'RN-01 Solta.' });
  service.createCase(app, root, project.id, suite.id, caseInput('Dois cupons', { tags: 'smoke, cupom:rn-01' }));

  // Os módulos vêm antes, e cada regra aparece uma vez, mesmo já em uso.
  const suggestions = service.tagSuggestions(app, root, project.id);
  assert.deepEqual(suggestions.map((tag) => tag.name), ['cupom', 'smoke', 'cupom:rn-01', 'cupom:rn-02']);
  assert.equal(suggestions[2].hint, 'Um por pedido.');
  assert.match(suggestions[3].hint!, /palavra…$/);
  assert.ok(suggestions[3].hint!.length <= 121);
  assert.deepEqual(service.getDoc(app, root, project.id, page).tags, ['cupom'], 'a página é do módulo, e não de uma regra');

  const related = service.docsForTags(app, root, project.id, ['cupom', 'cupom:rn-01', 'smoke']);
  assert.equal(related.pages.length, 1);
  assert.deepEqual(related.rules.map((rule) => [ruleStatement(rule), rule.page.id]), [['Um por pedido.', page]]);

  const report = service.projectReport(app, root, project.id, { period: '12m', version: '', tag: '' });
  assert.deepEqual(report.byModule.map((row) => row.tag), ['cupom', 'smoke']);
  assert.deepEqual(report.tags, ['cupom', 'smoke']);
});
