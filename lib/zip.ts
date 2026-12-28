import { Zip, ZipDeflate } from 'fflate';

// ZipEntry é um arquivo do .zip. O conteúdo pode vir em pedaços, para um anexo
// grande não passar inteiro pela memória.
export interface ZipEntry {
  name: string;
  modified?: Date;
  content: string | AsyncIterable<Uint8Array>;
}

// zipStream compacta os arquivos à medida que alguém lê o resultado.
export function zipStream(entries: Iterable<ZipEntry>): ReadableStream<Uint8Array<ArrayBuffer>> {
  let pending: Uint8Array[] = [];
  let failure: Error | null = null;
  const archive = new Zip((error, chunk) => {
    if (error) failure = error;
    else pending.push(chunk);
  });
  async function* chunks(): AsyncGenerator<Uint8Array<ArrayBuffer>> {
    for (const entry of entries) {
      const file = new ZipDeflate(entry.name);
      // O formato não guarda datas anteriores a 1980.
      file.mtime = entry.modified ?? new Date(1980, 0, 1);
      archive.add(file);
      if (typeof entry.content === 'string') {
        file.push(new TextEncoder().encode(entry.content), true);
      } else {
        for await (const chunk of entry.content) {
          file.push(chunk);
          yield* flush();
        }
        file.push(new Uint8Array(), true);
      }
      yield* flush();
    }
    archive.end();
    yield* flush();
  }
  function* flush() {
    if (failure) throw failure;
    const ready = pending;
    pending = [];
    for (const chunk of ready) if (chunk.length > 0) yield chunk as Uint8Array<ArrayBuffer>;
  }
  const source = chunks();
  return new ReadableStream({
    async pull(controller) {
      const { done, value } = await source.next();
      if (done) controller.close();
      else controller.enqueue(value);
    },
    async cancel() {
      await source.return(undefined);
    },
  });
}
