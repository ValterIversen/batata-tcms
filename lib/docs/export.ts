import { buildDocTree, fileExt, flattenDocs, isImage, type Attachment, type DocNode, type DocPage } from '../domain/index.ts';
import { zipStream, type ZipEntry } from '../zip.ts';
import { slug } from './render.ts';

// attachmentsFolder guarda as imagens usadas nas páginas exportadas.
const attachmentsFolder = 'anexos';

export interface ExportedFile {
  attachment: Attachment;
  content: () => AsyncIterable<Uint8Array>;
}

// DocExport são as páginas de um projeto a caminho de um .zip.
export interface DocExport {
  // pages são as publicadas, com o texto.
  pages: DocPage[];
  // baseUrl troca também os links escritos com o endereço completo.
  baseUrl: string;
  // indexTitle é o título do arquivo que lista as páginas em ordem.
  indexTitle: string;
  // open entrega uma imagem, ou null quando ela não existe mais.
  open: (attachmentId: number) => ExportedFile | null;
}

// zipName é o nome do arquivo baixado, como "docs-loja.zip".
export const zipName = (projectKey: string): string => `docs-${slug(projectKey)}.zip`;

const escapeLabel = (value: string): string => value.replace(/[[\]]/g, '\\$&');

// attachmentMarkdown é o trecho que mostra a imagem na página ou, em outros
// arquivos, o link para baixar.
export const attachmentMarkdown = (attachment: Attachment): string =>
  `${isImage(attachment) ? '!' : ''}[${escapeLabel(attachment.filename)}](/attachments/${attachment.id})`;

// exportDocs monta um .zip com uma pasta por página que tem outras dentro. Os
// links entre páginas e as imagens passam a apontar para os arquivos, então o
// resultado serve para um repositório ou para um agente ler do disco.
export function exportDocs(data: DocExport): ReadableStream<Uint8Array<ArrayBuffer>> {
  const tree = buildDocTree(data.pages);
  const nodes = flattenDocs(tree);
  const files = new Map<number, string>();
  placeFiles(files, tree, '', new Set(['readme', attachmentsFolder]));
  const used = new Map<number, { name: string; file: ExportedFile }>();
  const entries: ZipEntry[] = nodes.map(({ page }) => ({
    name: files.get(page.id)!,
    modified: page.updatedAt,
    content: `${frontMatter(page)}# ${page.title}\n\n${localLinks(data, page.body, files.get(page.id)!, files, used)}`.trimEnd() + '\n',
  }));
  for (const { name, file } of used.values()) {
    entries.push({ name, modified: file.attachment.createdAt, content: file.content() });
  }
  const index = nodes.map((node) => `${'  '.repeat(node.depth)}- [${escapeLabel(node.page.title)}](${files.get(node.page.id)})\n`);
  entries.push({ name: 'README.md', content: `# ${data.indexTitle}\n\n${index.join('')}` });
  return zipStream(entries);
}

// placeFiles escolhe o arquivo de cada página: "cupom.md" ou, quando há páginas
// dentro dela, "cupom/README.md".
function placeFiles(files: Map<number, string>, nodes: DocNode[], folder: string, used: Set<string>): void {
  for (const { page, children } of nodes) {
    const base = slug(page.title) || `pagina-${page.id}`;
    let name = base;
    for (let n = 2; used.has(name); n++) name = `${base}-${n}`;
    used.add(name);
    if (children.length === 0) {
      files.set(page.id, `${folder}${name}.md`);
    } else {
      files.set(page.id, `${folder}${name}/README.md`);
      placeFiles(files, children, `${folder}${name}/`, new Set(['readme']));
    }
  }
}

const dateOnly = (at: Date): string => at.toISOString().slice(0, 10);

// frontMatter leva o que não está no texto: tags, versão e última revisão.
function frontMatter(page: DocPage): string {
  const lines = [`title: ${JSON.stringify(page.title)}`];
  if (page.tags.length > 0) lines.push(`tags: [${page.tags.map((tag) => JSON.stringify(tag)).join(', ')}]`);
  lines.push(`version: ${page.version}`, `updated: ${dateOnly(page.updatedAt)}`);
  if (page.reviewedAt) lines.push(`reviewed: ${dateOnly(page.reviewedAt)}`);
  // A última mudança no sistema diz a quem lê do disco desde quando o texto vale.
  if (page.lastChange) {
    lines.push(`changed: ${dateOnly(page.lastChange.at)}`);
    if (page.lastChange.systemVersion) lines.push(`changed_in: ${JSON.stringify(page.lastChange.systemVersion)}`);
  }
  return `---\n${lines.join('\n')}\n---\n\n`;
}

// linkRe acha o destino de um link ou de uma imagem que aponta para dentro do
// Batata, nas duas formas do Markdown.
const linkRe = /(\]\(\s*|^\s*\[[^\]]+\]:\s*)((?:https?:\/\/[^\s/)]+)?)\/(?:projects\/(\d+)\/docs|attachments)\/(\d+)(#[^\s)"]*)?/gm;

// localLinks troca os endereços do Batata pelos arquivos do .zip e anota em used
// as imagens que precisam ir junto.
function localLinks(
  data: DocExport, body: string, from: string, files: Map<number, string>, used: Map<number, { name: string; file: ExportedFile }>,
): string {
  return body.replace(linkRe, (match, start: string, host: string, projectId: string | undefined, rawId: string, anchor = '') => {
    if (host && host !== data.baseUrl) return match;
    const id = Number(rawId);
    if (projectId) {
      const target = files.get(id);
      return target ? start + relative(from, target) + anchor : match;
    }
    if (!used.has(id)) {
      const file = data.open(id);
      if (!file) return match;
      used.set(id, { name: attachmentFile(file.attachment), file });
    }
    return start + relative(from, used.get(id)!.name);
  });
}

function attachmentFile({ id, filename }: Attachment): string {
  const extension = fileExt(filename);
  const name = slug(filename.slice(0, filename.length - extension.length));
  return `${attachmentsFolder}/${id}${name && `-${name}`}${extension.toLowerCase()}`;
}

// relative é o caminho de um arquivo do .zip até outro.
function relative(from: string, to: string): string {
  const fromParts = from.split('/').slice(0, -1);
  const toParts = to.split('/');
  let shared = 0;
  while (shared < fromParts.length && shared < toParts.length - 1 && fromParts[shared] === toParts[shared]) shared++;
  return '../'.repeat(fromParts.length - shared) + toParts.slice(shared).join('/');
}
