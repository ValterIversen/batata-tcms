import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { DatabaseSync, type SQLInputValue, type StatementSync } from 'node:sqlite';

import { ConflictError, NotFoundError } from '../domain/index.ts';
import { resourcePath } from '../root.ts';

// Row é uma linha como o SQLite devolve. Só a camada store a conhece: cada
// arquivo daqui a transforma no tipo do domínio.
export type Row = Record<string, any>;

export type Param = string | number | boolean | Date | Uint8Array | null | undefined;
type NamedParams = Record<string, Param>;

const maxCachedStatements = 500;

// Db é a porta de acesso ao SQLite. O driver é síncrono: entre dois awaits,
// nenhuma outra requisição mexe no banco.
export class Db {
  private raw: DatabaseSync;
  private statements = new Map<string, StatementSync>();
  private depth = 0;

  constructor(raw: DatabaseSync) {
    this.raw = raw;
  }

  // all devolve todas as linhas. Os parâmetros vão em ordem, ou em um objeto só
  // quando a consulta usa nomes, como ":project".
  all(sql: string, ...params: Param[] | [NamedParams]): Row[] {
    return this.guard(() => this.prepare(sql).all(...bind(params)) as Row[]);
  }

  // find devolve a primeira linha, ou undefined.
  find(sql: string, ...params: Param[] | [NamedParams]): Row | undefined {
    return this.guard(() => this.prepare(sql).get(...bind(params)) as Row | undefined);
  }

  // one devolve a primeira linha e falha quando não há nenhuma.
  one(sql: string, ...params: Param[] | [NamedParams]): Row {
    const row = this.find(sql, ...params);
    if (!row) throw new NotFoundError();
    return row;
  }

  // value devolve a primeira coluna da primeira linha.
  value(sql: string, ...params: Param[] | [NamedParams]): any {
    const row = this.one(sql, ...params);
    for (const key in row) return row[key];
  }

  run(sql: string, ...params: Param[] | [NamedParams]): void {
    this.guard(() => this.prepare(sql).run(...bind(params)));
  }

  exec(sql: string): void {
    this.raw.exec(sql);
  }

  // tx roda fn em uma transação, desfeita se ela lançar um erro. Uma transação
  // dentro de outra faz parte da de fora. fn precisa ser síncrona.
  tx<T>(fn: () => T): T {
    if (this.depth > 0) return fn();
    this.raw.exec('BEGIN IMMEDIATE');
    this.depth++;
    try {
      const result = fn();
      this.raw.exec('COMMIT');
      return result;
    } catch (error) {
      this.raw.exec('ROLLBACK');
      throw error;
    } finally {
      this.depth--;
    }
  }

  close(): void {
    this.statements.clear();
    this.raw.close();
  }

  private prepare(sql: string): StatementSync {
    let statement = this.statements.get(sql);
    if (!statement) {
      if (this.statements.size >= maxCachedStatements) this.statements.clear();
      statement = this.raw.prepare(sql);
      this.statements.set(sql, statement);
    }
    return statement;
  }

  // guard converte os erros do driver nos erros de domínio equivalentes.
  private guard<T>(fn: () => T): T {
    try {
      return fn();
    } catch (error) {
      if (error instanceof Error && error.message.includes('UNIQUE constraint failed')) throw new ConflictError();
      throw error;
    }
  }
}

function bind(params: Param[] | [NamedParams]): [SQLInputValue, ...SQLInputValue[]] {
  const [first] = params;
  if (params.length === 1 && first && Object.getPrototypeOf(first) === Object.prototype) {
    const named = Object.entries(first as NamedParams).map(([key, value]) => [key, toSql(value)]);
    return [Object.fromEntries(named)];
  }
  return (params as Param[]).map(toSql) as [SQLInputValue, ...SQLInputValue[]];
}

function toSql(value: Param): SQLInputValue {
  if (value === undefined) return null;
  if (typeof value === 'boolean') return value ? 1 : 0;
  if (value instanceof Date) return toUnix(value);
  return value;
}

export const toUnix = (at: Date): number => Math.floor(at.getTime() / 1000);
export const toDate = (unix: number): Date => new Date(unix * 1000);
export const nullDate = (unix: number | null): Date | null => (unix === null ? null : toDate(unix));

// openDatabase abre o banco SQLite, cria o diretório se necessário e aplica as
// migrations.
export function openDatabase(file: string): Db {
  if (file !== ':memory:') fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o750 });
  const raw = new DatabaseSync(file);
  // WAL permite leituras durante uma escrita de outro processo, como o backup;
  // busy_timeout evita "database is locked". O cache padrão do SQLite (2 MB)
  // obriga a reler o disco a cada tela num projeto grande; com 64 MB e o arquivo
  // mapeado em memória, as leituras ficam na RAM. É um teto: um banco pequeno
  // usa só o que tem.
  raw.exec(`
    PRAGMA busy_timeout = 5000;
    PRAGMA journal_mode = WAL;
    PRAGMA foreign_keys = ON;
    PRAGMA synchronous = NORMAL;
    PRAGMA cache_size = -65536;
    PRAGMA mmap_size = 268435456;
    PRAGMA temp_store = MEMORY;
  `);
  const db = new Db(raw);
  try {
    migrate(db);
  } catch (error) {
    db.close();
    throw new Error('aplicar migrations', { cause: error });
  }
  return db;
}

// codeMigrations são as poucas migrations que não dá para fazer em SQL.
const codeMigrations: Record<number, (db: Db) => void> = { 15: hashSessionIds };

// migrate aplica o que falta, na ordem. A tabela de controle é a mesma da
// versão 1, então um banco dela abre aqui sem conversão. Por isso o nome não muda.
export function migrate(db: Db, upTo = Infinity): void {
  const folder = resourcePath('lib', 'store', 'migrations');
  const files = new Map(
    fs.readdirSync(folder).filter((name) => name.endsWith('.sql')).map((name) => [parseInt(name, 10), path.join(folder, name)]),
  );
  const versions = [...files.keys(), ...Object.keys(codeMigrations).map(Number)].sort((a, b) => a - b);
  db.tx(() => {
    db.exec(`
      CREATE TABLE IF NOT EXISTS goose_db_version (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        version_id INTEGER NOT NULL,
        is_applied INTEGER NOT NULL,
        tstamp TIMESTAMP DEFAULT (datetime('now'))
      )`);
    const applied = new Set(db.all('SELECT version_id FROM goose_db_version').map((row) => row.version_id));
    if (!applied.has(0)) db.run('INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1)');
    for (const version of versions) {
      if (applied.has(version) || version > upTo) continue;
      const file = files.get(version);
      if (file) db.exec(fs.readFileSync(file, 'utf8'));
      else codeMigrations[version](db);
      db.run('INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)', version);
    }
  });
}

// hashSessionIds troca o identificador de cada sessão aberta pelo resumo dele,
// que é o que o banco passou a guardar. Quem já tinha entrado continua dentro. É
// em código porque o SQLite não calcula SHA-256.
function hashSessionIds(db: Db): void {
  for (const { id } of db.all('SELECT id FROM sessions')) {
    db.run('UPDATE sessions SET id = ? WHERE id = ?', createHash('sha256').update(id).digest('hex'), id);
  }
}
