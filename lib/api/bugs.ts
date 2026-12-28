import { attachmentMarkdown } from '../docs/index.ts';
import {
  bugKey, caseKey, ForbiddenError, NotFoundError, validBugStatus, ValidationError, validSeverity,
  type Attachment, type Bug, type BugFilter, type Project,
} from '../domain/index.ts';
import { sendAttachment } from '../http.ts';
import {
  attachToBugByKey, bugAssigneeByName, bugByKey, bugHistory, caseByKey, createBugs, inputFromBug, listBugs, openAttachment, updateBug,
  type BugDraft,
} from '../service/index.ts';
import { getBug } from '../store/index.ts';
import { integer, list as listOf, object, oneOrMany, readBody, text, type Body } from './body.ts';
import { idParam, json, link, projectOf, rfc3339, tagParam, uploadFrom, type Context, type Handler } from './router.ts';

const sharedFields = {
  title: text, description: text, steps: text, actual: text, expected: text, severity: text, status: text, environment: text,
  external_link: text, found_version: text, fixed_version: text, tags: listOf(text), assignee: text,
};
const newFields = { ...sharedFields, case: text, execution_id: integer };
const patchFields = { ...sharedFields, note: text };

const draftFrom = ({ external_link, found_version, fixed_version, execution_id, tags, ...body }: Body<typeof newFields>): BugDraft => ({
  ...body, title: body.title ?? '', tags: tags?.join(','), externalLink: external_link, foundVersion: found_version,
  fixedVersion: fixed_version, executionId: execution_id,
});

export const create: Handler = async (context) => {
  const drafts = (await oneOrMany(context.request, 'bugs', newFields)).map(draftFrom);
  const project = projectOf(context);
  const bugs = createBugs(context.app, context.user, project.key, drafts);
  return json({ bugs: bugs.map((bug) => bugSummary(context, project, bug)) }, 201);
};

export const list: Handler = (context) => {
  const { app, user, query } = context;
  const project = projectOf(context);
  const problems = new ValidationError();
  const filter: BugFilter = {
    tag: tagParam(query), version: (query.get('version') ?? '').trim(), query: query.get('q') ?? '',
    executionId: Math.trunc(Number(query.get('execution_id'))) || undefined,
  };
  const status = query.get('status') ?? '';
  const severity = query.get('severity') ?? '';
  if (validBugStatus(status)) filter.status = status;
  else if (status) problems.add('status', 'err.not_found');
  if (validSeverity(severity)) filter.severity = severity;
  else if (severity) problems.add('severity', 'err.not_found');
  const key = query.get('case');
  if (key) {
    try {
      filter.caseId = caseByKey(app, user, project.key, key).case.id;
    } catch (error) {
      if (!(error instanceof NotFoundError)) throw error;
      problems.add('case', 'err.not_found');
    }
  }
  problems.throwIfAny();
  return json({ bugs: listBugs(app, user, project.id, filter).map((bug) => bugSummary(context, project, bug)) });
};

export const read: Handler = (context) => {
  const { project, bug } = bugByKey(context.app, context.user, context.params.projectKey, context.params.bugKey);
  return bugResponse(context, project, bug);
};

// update muda só os campos enviados: o ausente fica como está, e o vazio é limpo.
export const update: Handler = async (context) => {
  const { app, user, params } = context;
  const body = await readBody(context.request, object(patchFields));
  const { project, bug } = bugByKey(app, user, params.projectKey, params.bugKey);
  const input = inputFromBug(bug);
  updateBug(app, user, bug.id, {
    ...input,
    title: body.title ?? input.title,
    description: body.description ?? input.description,
    steps: body.steps ?? input.steps,
    actual: body.actual ?? input.actual,
    expected: body.expected ?? input.expected,
    severity: body.severity ?? input.severity,
    status: body.status ?? input.status,
    environment: body.environment ?? input.environment,
    externalLink: body.external_link ?? input.externalLink,
    foundVersion: body.found_version ?? input.foundVersion,
    fixedVersion: body.fixed_version ?? input.fixedVersion,
    tags: body.tags?.join(',') ?? input.tags,
    assigneeId: body.assignee === undefined ? input.assigneeId : bugAssigneeByName(app, project.id, body.assignee),
    note: body.note,
  });
  return bugResponse(context, project, getBug(app.db, bug.id));
};

function bugResponse(context: Context, project: Project, bug: Bug): Response {
  const events = bugHistory(context.app, context.user, bug.id);
  return json({
    ...bugSummary(context, project, bug),
    description: bug.description,
    steps: bug.steps,
    actual: bug.actual,
    expected: bug.expected,
    environment: bug.environment,
    external_link: bug.externalLink,
    attachments: bug.attachments.map(attachmentJson),
    history: events.map((event) => ({
      from: event.from, to: event.to, by: event.userName, via: event.via, note: event.note, at: rfc3339(event.createdAt),
    })),
  });
}

export const bugSummary = (context: Context, project: Project, bug: Bug) => ({
  id: bug.id,
  key: bugKey(project.key, bug.seq),
  title: bug.title,
  severity: bug.severity,
  status: bug.status,
  tags: bug.tags,
  found_version: bug.foundVersion,
  fixed_version: bug.fixedVersion,
  assignee: bug.assigneeName,
  created_at: rfc3339(bug.createdAt),
  url: link(context, `/projects/${project.id}/bugs/${bug.id}`),
  case: bug.caseSeq ? caseKey(project.key, bug.caseSeq) : undefined,
  execution_id: bug.executionId ?? undefined,
});

export const attach: Handler = async (context) => {
  const { app, user, params } = context;
  return json(attachmentJson(await attachToBugByKey(app, user, params.projectKey, params.bugKey, await uploadFrom(context))), 201);
};

// download entrega o arquivo, para o agente de quem corrige ver a evidência.
export const download: Handler = ({ app, user, request, params }) => {
  try {
    const { attachment, path } = openAttachment(app, user, idParam(params, 'attachmentID'));
    return sendAttachment(request, attachment, path);
  } catch (error) {
    // Para quem está fora do projeto, o anexo não existe.
    throw error instanceof ForbiddenError ? new NotFoundError() : error;
  }
};

export const attachmentJson = (attachment: Attachment) => ({
  id: attachment.id,
  filename: attachment.filename,
  mime: attachment.mime,
  size: attachment.size,
  download: `/api/v1/attachments/${attachment.id}`,
  // Na documentação, quem envia a imagem precisa do trecho para pôr no texto.
  markdown: attachment.ownerType === 'doc' ? attachmentMarkdown(attachment) : undefined,
});
