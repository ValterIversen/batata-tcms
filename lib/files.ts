import { randomBytes } from 'node:crypto';
import fs from 'node:fs';
import { open, rm } from 'node:fs/promises';
import path from 'node:path';

import { fileExt } from './domain/index.ts';
import { SystemError } from './errors.ts';

// maxFileSize limita cada anexo. Cabe a gravação de alguns minutos de tela.
export const maxFileSize = 100 * 1024 * 1024;

// FileTooLargeError é lançado quando o anexo passa de maxFileSize.
export class FileTooLargeError extends SystemError {
  static kind = 'FileTooLargeError';

  constructor() {
    super('arquivo maior que o limite permitido');
  }
}

export type Content = Iterable<Uint8Array> | AsyncIterable<Uint8Array>;

// FileStorage guarda os anexos em disco, ao lado do banco.
export class FileStorage {
  private root: string;

  constructor(root: string) {
    this.root = path.resolve(/* turbopackIgnore: true */ root);
    fs.mkdirSync(this.root, { recursive: true, mode: 0o750 });
  }

  // save escreve o conteúdo e devolve a chave de armazenamento e o tamanho. A
  // chave é aleatória, então o nome enviado pelo usuário nunca toca o disco.
  async save(content: Content, filename: string, limit = maxFileSize): Promise<{ key: string; size: number }> {
    const name = randomBytes(16).toString('hex') + safeExt(filename);
    // Duas letras de prefixo espalham os arquivos em subpastas, para não deixar
    // um diretório gigante.
    const key = `${name.slice(0, 2)}/${name}`;
    const full = this.resolve(key);
    fs.mkdirSync(path.dirname(full), { recursive: true, mode: 0o750 });
    const file = await open(full, 'wx', 0o640);
    let size = 0;
    try {
      for await (const chunk of content) {
        size += chunk.length;
        if (size > limit) throw new FileTooLargeError();
        await file.writeFile(chunk);
      }
    } catch (error) {
      await file.close();
      await rm(full, { force: true });
      throw error;
    }
    await file.close();
    return { key, size };
  }

  // path devolve o caminho do arquivo no disco, ou null quando ele não existe.
  path(key: string): string | null {
    const full = this.resolve(key);
    return fs.existsSync(full) ? full : null;
  }

  delete(key: string): void {
    fs.rmSync(this.resolve(key), { force: true });
  }

  // resolve impede que uma chave manipulada, como "../../etc/passwd", escape do
  // diretório base.
  private resolve(key: string): string {
    const full = path.join(/* turbopackIgnore: true */ this.root, path.posix.normalize(`/${key}`));
    if (!full.startsWith(this.root + path.sep) || full.endsWith(path.sep)) throw new Error('chave de armazenamento inválida');
    return full;
  }
}

// safeExt mantém só extensões curtas e alfanuméricas.
function safeExt(filename: string): string {
  const ext = fileExt(filename).toLowerCase();
  return /^\.[a-z0-9]{1,5}$/.test(ext) ? ext : '';
}
