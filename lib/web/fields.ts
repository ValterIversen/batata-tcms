import type { Logo } from '../store/index.ts';
import type { Upload } from '../service/index.ts';
import { invalid } from '../domain/index.ts';

// maxLogoBytes limita a logo. Ela é exibida em 45x45, então não há motivo para aceitar
// arquivos grandes.
const maxLogoBytes = 1 << 20;

// A extensão vale mais que o tipo declarado, porque navegadores enviam tipos diferentes
// para SVG.
const imageTypes: Record<string, string> = {
  png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', svg: 'image/svg+xml', webp: 'image/webp',
};

// Fields lê os campos de um formulário enviado.
export class Fields {
  private data: FormData;

  constructor(data: FormData) {
    this.data = data;
  }

  // raw devolve o campo como foi digitado, para senhas.
  raw(name: string): string {
    const value = this.data.get(name);
    return typeof value === 'string' ? value : '';
  }

  text(name: string): string {
    return this.raw(name).trim();
  }

  // id lê um campo que guarda um identificador; vazio ou inválido vira zero.
  id(name: string): number {
    return toId(this.raw(name));
  }

  all(name: string): string[] {
    return this.data.getAll(name).filter((value) => typeof value === 'string');
  }

  // ids lê uma lista de caixas marcadas, descartando o que não for número.
  ids(name: string): number[] {
    return this.all(name).map(toId).filter(Boolean);
  }

  // files traz os arquivos escolhidos. Quando não há nenhum, o navegador manda um vazio.
  files(name: string): File[] {
    return this.data.getAll(name).filter((value) => value instanceof File && value.size > 0) as File[];
  }

  uploads(name: string): Upload[] {
    return this.files(name).map(toUpload);
  }

  // logo devolve a imagem enviada, ou null para manter a atual.
  async logo(): Promise<Logo | null> {
    const [file] = this.files('logo');
    if (!file) return null;
    if (file.size > maxLogoBytes) throw invalid('logo', 'err.logo_format');
    const mime = imageTypes[file.name.split('.').pop()!.toLowerCase()] ?? file.type;
    return { data: new Uint8Array(await file.arrayBuffer()), mime };
  }
}

const toId = (value: string): number => {
  const id = Number(value);
  return Number.isSafeInteger(id) && id > 0 ? id : 0;
};

const toUpload = (file: File): Upload =>
  ({ filename: file.name, mime: file.type, content: file.stream() as unknown as AsyncIterable<Uint8Array> });
