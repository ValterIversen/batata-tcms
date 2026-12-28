'use server';

import * as service from '@/lib/service/index.ts';
import { SheetPreview } from '@/components/cases/sheetpreview.tsx';
import { invalid, type Priority } from '@/lib/domain/index.ts';
import { action, orFlash, previousPath, type ActionContext, type Done } from '@/lib/web/action.ts';
import type { Fields } from '@/lib/web/fields.ts';
import { caseUrl, projectUrl } from '@/lib/web/urls.ts';

const casesUrl = (projectId: number): string => projectUrl(projectId, 'cases');

// suiteAction roda uma ação da árvore de suítes. O que ela recusa vira aviso na lista.
const suiteAction = <A extends (string | number)[]>(
  flash: string, run: (context: ActionContext, projectId: number, ...args: A) => unknown,
) => action((context, projectId: number, ...args: A): Promise<Done> => orFlash(casesUrl(projectId), () => {
  run(context, projectId, ...args);
  return { to: casesUrl(projectId), flash };
}));

export const createSuite = suiteAction('suites.created', ({ app, user, form }, projectId, parentId: number) =>
  service.createSuite(app, user, projectId, parentId || null, form.text('name')));

export const renameSuite = suiteAction('suites.renamed', ({ app, user, form }, _projectId, suiteId: number) =>
  service.renameSuite(app, user, suiteId, form.text('name')));

export const archiveSuite = suiteAction('suites.archived_ok', ({ app, user }, _projectId, suiteId: number) =>
  service.setSuiteArchived(app, user, suiteId, true));

export const restoreSuite = suiteAction('suites.restored_ok', ({ app, user }, _projectId, suiteId: number) =>
  service.setSuiteArchived(app, user, suiteId, false));

export const deleteSuite = suiteAction('suites.deleted', ({ app, user }, _projectId, suiteId: number) =>
  service.deleteSuite(app, user, suiteId));

// dropSuite e dropCase atendem o arrastar e soltar. Quem arrasta continua na tela em que
// está. Destino zero é a raiz.
export const dropSuite = action(async ({ app, user }, projectId: number, suiteId: number, parentId: number) => {
  const to = await previousPath(casesUrl(projectId));
  return orFlash(to, () => {
    service.moveSuite(app, user, suiteId, parentId || null);
    return { to, flash: 'suites.moved' };
  });
});

export const dropCase = action(async ({ app, user }, projectId: number, caseId: number, suiteId: number) => {
  const to = await previousPath(casesUrl(projectId));
  return orFlash(to, () => {
    service.moveCase(app, user, caseId, suiteId);
    return { to, flash: 'cases.moved' };
  });
});

function inputFrom(form: Fields): service.CaseInput {
  const expected = form.all('step_expected');
  return {
    title: form.text('title'), description: form.text('description'), preconditions: form.text('preconditions'),
    testData: form.text('test_data'), accountIds: form.ids('account_ids'), priority: form.text('priority') as Priority,
    typeId: form.id('type_id'), automated: form.raw('automated') !== '', tags: form.text('tags'),
    steps: form.all('step_action').map((action, i) => ({ action, expected: expected[i] ?? '' })),
  };
}

export const createCase = action(({ app, user, form }, projectId: number) => {
  const suiteId = form.id('suite_id');
  if (!suiteId) throw invalid('suite_id', 'err.required');
  const { case: created } = service.createCase(app, user, projectId, suiteId, inputFrom(form));
  return { to: caseUrl(projectId, created.id), flash: 'cases.created' };
});

// unlocked roda uma ação sobre uma versão. Se alguém a congelou nesse meio-tempo, a pessoa
// volta para o caso com o aviso.
function unlocked(projectId: number, caseId: number, run: () => Done): Done {
  try {
    return run();
  } catch (error) {
    if (service.isRule(error, 'version_locked')) return { to: caseUrl(projectId, caseId), error: 'err.version_locked' };
    throw error;
  }
}

export const updateCase = action(({ app, user, form }, projectId: number, caseId: number, versionId: number) =>
  unlocked(projectId, caseId, () => {
    service.updateCaseVersion(app, user, caseId, versionId, inputFrom(form));
    const suiteId = form.id('suite_id');
    if (suiteId && suiteId !== service.getCase(app, user, caseId).case.suiteId) service.moveCase(app, user, caseId, suiteId);
    return { to: caseUrl(projectId, caseId), flash: 'cases.updated' };
  }));

export const markReady = action(({ app, user }, projectId: number, caseId: number, versionId: number) =>
  unlocked(projectId, caseId, () => {
    service.markVersionReady(app, user, caseId, versionId);
    return { to: caseUrl(projectId, caseId), flash: 'cases.ready_ok' };
  }));

// confirmDocs tira o aviso de mudança no sistema: alguém conferiu, e o caso continua certo.
export const confirmDocs = action(({ app, user }, projectId: number, caseId: number, versionId: number) => {
  service.confirmCaseDocs(app, user, caseId, versionId);
  return { to: caseUrl(projectId, caseId), flash: 'cases.docs_checked_ok' };
});

// newDraft já abre o rascunho no editor: é o que a pessoa quer em seguida.
export const newDraft = action(({ app, user }, projectId: number, caseId: number, versionId: number) => {
  const draft = service.newDraftFrom(app, user, caseId, versionId);
  return { to: caseUrl(projectId, caseId, 'versions', draft.id, 'edit'), flash: 'cases.draft_created' };
});

export const duplicateCase = action(({ app, user }, projectId: number, caseId: number) => orFlash(caseUrl(projectId, caseId), () => ({
  to: caseUrl(projectId, service.duplicateCase(app, user, caseId).id), flash: 'cases.duplicated',
})));

// caseAction roda uma ação de um clique e volta para o caso.
const caseAction = (flash: string, run: (context: ActionContext, caseId: number) => void) =>
  action((context, projectId: number, caseId: number): Promise<Done> => orFlash(caseUrl(projectId, caseId), () => {
    run(context, caseId);
    return { to: caseUrl(projectId, caseId), flash };
  }));

export const moveCase = caseAction('cases.moved', ({ app, user, form }, caseId) =>
  service.moveCase(app, user, caseId, form.id('suite_id')));

export const archiveCase = caseAction('cases.archived_ok', ({ app, user }, caseId) => service.setCaseArchived(app, user, caseId, true));

export const restoreCase = caseAction('cases.restored_ok', ({ app, user }, caseId) => service.setCaseArchived(app, user, caseId, false));

export const deleteCase = action(({ app, user }, projectId: number, caseId: number) => orFlash(caseUrl(projectId, caseId), () => {
  service.deleteCase(app, user, caseId);
  return { to: casesUrl(projectId), flash: 'cases.deleted' };
}));

// bulk aplica uma ação aos casos marcados na lista.
export const bulk = action(async ({ app, user, form }, projectId: number) => {
  const to = await previousPath(casesUrl(projectId));
  const ids = form.ids('case_ids');
  const actions: Record<string, () => number> = {
    move: () => service.moveCases(app, user, ids, form.id('suite_id')),
    ready: () => service.markCasesReady(app, user, ids),
    archive: () => service.archiveCases(app, user, ids),
  };
  return orFlash(to, () => {
    const done = actions[form.text('action')]?.() ?? 0;
    return done > 0 ? { to, flash: 'cases.bulk_done', count: done } : { to, error: 'cases.bulk_none' };
  });
});

// previewSheet lê a planilha ou o XML do TestLink e mostra o que vai entrar, sem gravar
// nada. Na confirmação o conteúdo volta no próprio formulário.
export const previewSheet = action(async ({ app, user, form, t }, projectId: number) => {
  const [file] = form.files('file');
  if (file && file.size > service.maxSheetBytes) throw invalid('file', 'err.sheet_too_large');
  const content = new Uint8Array(await file?.arrayBuffer() ?? 0);
  const sheet = service.previewCaseSheet(app, user, projectId, content, t('import.default_suite'));
  return { view: <SheetPreview projectId={projectId} sheet={sheet} content={service.decodeSheet(content)} t={t} /> };
});

export const importSheet = action(({ app, user, form, t }, projectId: number) => orFlash(projectUrl(projectId, 'cases/import'), () => {
  const content = new TextEncoder().encode(form.raw('content'));
  const created = service.importCaseSheet(app, user, projectId, content, t('import.default_suite'));
  return { to: `${casesUrl(projectId)}?status=draft`, flash: 'import.done', count: created };
}));
