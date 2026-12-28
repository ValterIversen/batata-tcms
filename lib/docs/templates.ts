import fs from 'node:fs';

import { resourcePath } from '../root.ts';

// DocTemplate é um modelo de página, a estrutura pronta para a pessoa preencher:
// "module" descreve uma parte do sistema e as regras dela, e "flow", um caminho do
// usuário, passo a passo.
export type DocTemplate = 'module' | 'flow';

// docTemplates lista os modelos na ordem da tela.
export const docTemplates: DocTemplate[] = ['module', 'flow'];

// templateBody devolve o texto do modelo no idioma pedido. Um modelo desconhecido
// é uma página em branco.
export const templateBody = (template: string, locale: string): string =>
  (docTemplates as string[]).includes(template)
    ? fs.readFileSync(resourcePath('lib', 'docs', 'templates', `${template}.${locale === 'en' ? 'en' : 'pt-BR'}.md`), 'utf8')
    : '';
