import fs from 'node:fs';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { Readable, type Writable } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import { createGzip } from 'node:zlib';

// backup escreve em out um .tar.gz com o banco e os anexos. Pode rodar com o
// servidor no ar: o VACUUM INTO tira uma cópia consistente do SQLite.
export async function backup(databasePath: string, attachmentsDir: string, out: Writable, end = true): Promise<void> {
  const tmp = fs.mkdtempSync(path.join(path.dirname(databasePath), 'backup-'));
  try {
    const snapshot = path.join(tmp, 'batata.db');
    // Abre sem aplicar migrations: copiar o banco não pode alterá-lo.
    const db = new DatabaseSync(databasePath, { timeout: 5000 });
    try {
      db.prepare('VACUUM INTO ?').run(snapshot);
    } finally {
      db.close();
    }
    await pipeline(Readable.from(archive(snapshot, attachmentsDir)), createGzip(), out, { end });
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

const blockSize = 512;

async function* archive(snapshot: string, attachmentsDir: string): AsyncGenerator<Uint8Array> {
  // O banco vai primeiro: um anexo enviado durante o backup pode sobrar na cópia,
  // mas nenhum registro fica sem o seu arquivo.
  yield* tarFile(snapshot, 'batata.db');
  if (fs.existsSync(attachmentsDir)) {
    for (const entry of fs.readdirSync(attachmentsDir, { recursive: true, withFileTypes: true })) {
      if (!entry.isFile()) continue;
      const file = path.join(entry.parentPath, entry.name);
      yield* tarFile(file, `attachments/${path.relative(attachmentsDir, file).split(path.sep).join('/')}`);
    }
  }
  // Dois blocos vazios encerram o arquivo.
  yield Buffer.alloc(blockSize * 2);
}

async function* tarFile(file: string, name: string): AsyncGenerator<Uint8Array> {
  let handle: fs.promises.FileHandle;
  try {
    handle = await fs.promises.open(file);
  } catch (error) {
    // O anexo foi excluído enquanto o backup rodava.
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return;
    throw error;
  }
  try {
    const { size, mtime } = await handle.stat();
    yield tarHeader(name, size, mtime);
    if (size > 0) yield* handle.createReadStream({ start: 0, end: size - 1, autoClose: false }) as AsyncIterable<Uint8Array>;
    yield Buffer.alloc((blockSize - (size % blockSize)) % blockSize);
  } finally {
    await handle.close();
  }
}

// tarHeader monta o cabeçalho de um arquivo no formato ustar. Os nomes daqui são
// curtos: cabem nos 100 bytes do campo.
function tarHeader(name: string, size: number, modified: Date): Buffer {
  const header = Buffer.alloc(blockSize);
  const octal = (value: number, length: number) => `${value.toString(8).padStart(length - 1, '0')}\0`;
  header.write(name, 0, 100);
  header.write(octal(0o600, 8), 100);
  header.write(octal(0, 8), 108);
  header.write(octal(0, 8), 116);
  if (size < 8 ** 11) {
    header.write(octal(size, 12), 124);
  } else {
    // Acima de 8 GB o tamanho vai em binário, como faz o tar do GNU.
    header.writeUInt8(0x80, 124);
    header.writeBigUInt64BE(BigInt(size), 128);
  }
  header.write(octal(Math.floor(modified.getTime() / 1000), 12), 136);
  header.write('        ', 148);
  header.write('0', 156);
  header.write('ustar\x0000', 257);
  header.write(`${header.reduce((sum, byte) => sum + byte, 0).toString(8).padStart(6, '0')}\0 `, 148);
  return header;
}
