import fs from 'node:fs';

import type { Project } from '../domain/index.ts';
import { resourcePath } from '../root.ts';
import { zipStream } from '../zip.ts';

// Monta o que se entrega a um agente de IA: a skill do projeto e o pedido que gera
// uma planilha de casos em um chat comum.

const template = (name: string): string => fs.readFileSync(resourcePath('lib', 'agentkit', 'templates', name), 'utf8');

const language = (locale: string): string => (locale.startsWith('pt') ? 'pt-BR' : 'en');

type SkillProject = Pick<Project, 'id' | 'key' | 'name'>;

// skillSlug é o nome da skill, e também da pasta em que ela é instalada.
export const skillSlug = (project: SkillProject): string => `batata-${project.key.toLowerCase()}`;

// skill devolve o SKILL.md do projeto no idioma pedido.
export function skill(locale: string, project: SkillProject, baseUrl: string): string {
  const values: Record<string, string> = {
    BaseURL: baseUrl,
    ID: String(project.id),
    Key: project.key,
    // O nome entra em títulos e no cabeçalho: uma linha só.
    Name: project.name.split(/\s+/).filter(Boolean).join(' '),
    Slug: skillSlug(project),
  };
  const fill = (text: string): string => text.replace(/\{\{(\w+)\}\}/g, (mark, name: string) => values[name] ?? mark);
  return template(`skill.${language(locale)}.md`)
    // A descrição fica no cabeçalho YAML, e uma string JSON também é uma string YAML
    // válida.
    .replace(/\{\{quote "(.*)"\}\}/, (_, text: string) => JSON.stringify(fill(text)).replaceAll('{{', '{\\u007b'))
    .replace(/\{\{(\w+)\}\}/g, fill);
}

// skillZip devolve a skill dentro da pasta dela, pronta para descompactar na pasta
// de skills do agente.
export const skillZip = (locale: string, project: SkillProject, baseUrl: string, now: Date): ReadableStream<Uint8Array<ArrayBuffer>> =>
  zipStream([{ name: `${skillSlug(project)}/SKILL.md`, modified: now, content: skill(locale, project, baseUrl) }]);

// csvPrompt é o pedido para um chat de IA devolver a planilha de casos.
export const csvPrompt = (locale: string): string => template(`csv.${language(locale)}.txt`).trim();
