import { exportDocs, ruleChanges, zipName } from '../docs/index.ts';
import {
  buildDocTree, caseKey, countCovered, docPathKey, docPaths, flattenDocs, isCovered, isStale, NotFoundError, ruleStatement, suggestedTag,
  ValidationError,
  type CaseRef, type DocPage, type DocRuleChange, type DocVersion, type Project,
} from '../domain/index.ts';
import {
  attachToDocs, docChanges, docExport, docHistory, docProposal, getDoc, listDocs, proposeDocs, ruleCoverage, searchDocs,
} from '../service/index.ts';
import { flag, list as listOf, oneOrMany, text } from './body.ts';
import { attachmentJson } from './bugs.ts';
import { idParam, json, link, projectOf, rfc3339, tagParam, uploadFrom, type Context, type Handler } from './router.ts';

// docLink é o endereço para usar em um link dentro do texto de outra página.
const docLink = (project: Project, pageId: number): string => `/projects/${project.id}/docs/${pageId}`;

const docUrl = (context: Context, project: Project, pageId: number): string => link(context, docLink(project, pageId));

// under diz se o caminho é o pedido no filtro ou está dentro dele.
function under(query: URLSearchParams): (path: string) => boolean {
  const wanted = docPathKey(query.get('path') ?? '');
  return (path) => {
    const key = docPathKey(path);
    return !wanted || key === wanted || key.startsWith(`${wanted} / `);
  };
}

// list traz as páginas. Com body=true vêm também os textos, para o agente ler o módulo
// inteiro em um pedido só.
export const list: Handler = (context) => {
  const { app, user, query } = context;
  const project = projectOf(context);
  const withBody = query.get('body') === 'true';
  const pages = listDocs(app, user, project.id, { withBody });
  const paths = docPaths(pages);
  const search = (query.get('q') ?? '').trim();
  const found: { page: DocPage; snippet?: string }[] = search
    ? searchDocs(app, user, project.id, search)
    : flattenDocs(buildDocTree(pages)).map(({ page }) => ({ page }));

  const tag = tagParam(query);
  const inside = under(query);
  const docs = found
    .filter(({ page }) => inside(paths.get(page.id)!) && (!tag || page.tags.includes(tag)))
    .map(({ page, snippet }) => ({ ...docSummary(context, project, page, paths), snippet, body: withBody ? page.body : undefined }));
  return json({ docs, total: docs.length });
};

const docSummary = (context: Context, project: Project, page: DocPage, paths: Map<number, string>) => ({
  id: page.id,
  path: paths.get(page.id),
  title: page.title,
  tags: page.tags,
  version: page.version,
  pending: page.pending,
  needs_review: isStale(page, context.app.now()),
  reviewed_at: page.reviewedAt && rfc3339(page.reviewedAt),
  updated_at: rfc3339(page.updatedAt),
  url: docUrl(context, project, page.id),
  link: docLink(project, page.id),
  last_change: page.lastChange && {
    version: page.lastChange.number, system_version: page.lastChange.systemVersion, at: rfc3339(page.lastChange.at),
  },
});

// read entrega uma página com o texto e, se houver, a proposta que espera aprovação.
export const read: Handler = (context) => {
  const { app, user } = context;
  const project = projectOf(context);
  const page = getDoc(app, user, project.id, idParam(context.params, 'docID'));
  const pages = listDocs(app, user, project.id, { archived: page.archived });
  const paths = docPaths(pages);
  const proposal = page.pending ? docProposal(app, user, project.id, page.id).proposal : null;
  return json({
    ...docSummary(context, project, page, paths),
    body: page.body,
    author: page.authorName,
    via: page.via,
    archived: page.archived,
    children: pages.filter((other) => other.parentId === page.id).map((other) => ({ id: other.id, path: paths.get(other.id) })),
    proposal: proposal
      ? {
          body: proposal.body, tags: proposal.tags, note: proposal.note, author: proposal.authorName, via: proposal.via,
          at: rfc3339(proposal.createdAt), behavior: proposal.behavior, system_version: proposal.systemVersion,
        }
      : undefined,
  });
};

const historyOf = (context: Context): DocVersion[] =>
  docHistory(context.app, context.user, projectOf(context).id, idParam(context.params, 'docID')).versions;

// versionJson é a versão publicada na posição dada da lista, com as regras que ela mudou
// em relação à anterior.
const versionJson = (all: DocVersion[], index: number, withBody: boolean) => {
  const version = all[index];
  return {
    version: version.number, title: version.title, tags: version.tags, note: version.note, behavior: version.behavior,
    system_version: version.systemVersion, author: version.authorName, via: version.via, approved_by: version.approvedBy,
    at: rfc3339(version.createdAt),
    rules: rulesJson(ruleChanges(all[index + 1]?.body ?? '', version.body)),
    body: withBody ? version.body : undefined,
  };
};

const rulesJson = (changes: DocRuleChange[]) => changes.map(({ code, kind, before, after }) => ({ code, change: kind, before, after }));

// versions lista as versões publicadas, da mais nova para a mais antiga. Com body=true
// vêm também os textos.
export const versions: Handler = (context) => {
  const all = historyOf(context);
  const withBody = context.query.get('body') === 'true';
  return json({ versions: all.map((_, i) => versionJson(all, i, withBody)), total: all.length });
};

// version entrega uma versão antiga com o texto, para comparar o que o sistema fazia com
// o que ele faz hoje.
export const version: Handler = (context) => {
  const all = historyOf(context);
  const index = all.findIndex((item) => item.number === idParam(context.params, 'number'));
  if (index < 0) throw new NotFoundError();
  return json(versionJson(all, index, true));
};

// changes é a linha do tempo: as mudanças no sistema registradas na documentação, da
// mais nova para a mais antiga.
export const changes: Handler = (context) => {
  const { app, user, query } = context;
  const project = projectOf(context);
  const problems = new ValidationError();
  const filter = {
    tag: tagParam(query),
    systemVersion: (query.get('system_version') ?? '').trim(),
    from: parseDay(problems, 'since', query, false),
    to: parseDay(problems, 'until', query, true),
  };
  problems.throwIfAny();

  const paths = docPaths(listDocs(app, user, project.id));
  const inside = under(query);
  const items = docChanges(app, user, project.id, filter)
    .filter(({ version }) => inside(paths.get(version.pageId) ?? ''))
    .map(({ version, rules }) => ({
      doc_id: version.pageId, path: paths.get(version.pageId), url: docUrl(context, project, version.pageId), version: version.number,
      system_version: version.systemVersion, note: version.note, tags: version.tags, author: version.authorName, via: version.via,
      at: rfc3339(version.createdAt), rules: rulesJson(rules),
    }));
  return json({ changes: items, total: items.length });
};

// parseDay lê uma data como 2026-12-31 ou com o horário completo. O fim de um período
// vale até o último segundo do dia.
function parseDay(problems: ValidationError, field: string, query: URLSearchParams, endOfDay: boolean): Date | null {
  const value = (query.get(field) ?? '').trim();
  if (!value) return null;
  const day = /^(\d{4})-(\d\d)-(\d\d)$/.exec(value);
  if (day) {
    const [year, month, date] = day.slice(1).map(Number);
    const start = new Date(year, month - 1, date);
    // "2026-02-31" viraria 3 de março.
    if (start.getMonth() === month - 1 && start.getDate() === date) {
      return endOfDay ? new Date(new Date(year, month - 1, date + 1).getTime() - 1000) : start;
    }
  } else if (/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$/.test(value) && !Number.isNaN(Date.parse(value))) {
    return new Date(value);
  }
  problems.add(field, 'err.invalid_date');
  return null;
}

// propose guarda os textos como propostas. Publicar é decisão de uma pessoa, na tela.
export const propose: Handler = async (context) => {
  const bodies = await oneOrMany(context.request, 'docs', {
    path: text, body: text, tags: listOf(text), note: text, behavior: flag, system_version: text,
  });
  const project = projectOf(context);
  const results = proposeDocs(context.app, context.user, project.id, bodies.map(({ system_version, path = '', body = '', ...rest }) =>
    ({ ...rest, path, body, systemVersion: system_version })));
  const unchanged = results.filter((result) => result.unchanged).length;
  return json({
    docs: results.map(({ page, path, unchanged }) => ({
      id: page.id, path, status: unchanged ? 'unchanged' : 'proposed', url: docUrl(context, project, page.id), link: docLink(project, page.id),
    })),
    proposed: results.length - unchanged,
    unchanged,
  }, 201);
};

// rules diz quais regras de negócio têm caso de teste. É por onde o agente descobre o
// que falta testar e com que tag criar cada caso.
export const rules: Handler = (context) => {
  const { app, user, query } = context;
  const project = projectOf(context);
  const coverage = ruleCoverage(app, user, project.id);
  const paths = docPaths(listDocs(app, user, project.id));
  const tag = tagParam(query);
  const found = coverage.rules.filter((rule) => !tag || rule.page.tags.includes(tag));
  const unknown = coverage.unknown.filter((rule) => !tag || rule.tag.startsWith(`${tag}:`));
  const only = query.get('covered');
  return json({
    rules: found.filter((rule) => !only || isCovered(rule) === (only === 'true')).map((rule) => ({
      code: rule.code,
      text: ruleStatement(rule),
      tag: suggestedTag(rule),
      page: { id: rule.page.id, path: paths.get(rule.page.id), url: `${docUrl(context, project, rule.page.id)}#${rule.id}` },
      covered: isCovered(rule),
      ambiguous: rule.shared,
      cases: caseKeys(project, rule.cases),
      open_bugs: rule.openBugs,
    })),
    total: found.length,
    covered: countCovered(found),
    unknown_tags: unknown.map((rule) => ({ tag: rule.tag, cases: caseKeys(project, rule.cases) })),
  });
};

const caseKeys = (project: Project, refs: CaseRef[]): string[] => refs.map((ref) => caseKey(project.key, ref.seq));

// attach recebe uma imagem para usar no texto das páginas.
export const attach: Handler = async (context) => {
  const project = projectOf(context);
  return json(attachmentJson(await attachToDocs(context.app, context.user, project.id, await uploadFrom(context))), 201);
};

// exportZip entrega a documentação em arquivos .md, para um agente ler do disco ou para
// guardar no repositório.
export const exportZip: Handler = (context) => {
  const project = projectOf(context);
  return new Response(exportDocs(docExport(context.app, context.user, project.id, project.name)), {
    headers: { 'Content-Type': 'application/zip', 'Content-Disposition': `attachment; filename="${zipName(project.key)}"` },
  });
};
