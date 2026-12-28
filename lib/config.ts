import path from 'node:path';

// Config reúne as configurações da instalação, todas vindas de variáveis de
// ambiente com o prefixo BATATA_.
export interface Config {
  port: number;
  dataDir: string;
  // databasePath é o arquivo SQLite dentro do diretório de dados.
  databasePath: string;
  // attachmentsDir guarda os anexos de execuções, bugs e documentação.
  attachmentsDir: string;
  baseUrl: string;
  // sessionTtl vem em milissegundos.
  sessionTtl: number;
  secureCookie: boolean;
  // E-mail é opcional; serve para recuperar a senha e para a confirmação em duas
  // etapas.
  smtp: SmtpConfig | null;
}

export interface SmtpConfig {
  host: string;
  user: string;
  password: string;
  from: string;
}

// loadConfig lê o ambiente aplicando valores padrão que funcionam sem
// configuração nenhuma, para que `docker compose up -d` baste.
export function loadConfig(env: Record<string, string | undefined> = process.env): Config {
  const read = (key: string, fallback = '') => env[key]?.trim() || fallback;
  const dataDir = read('BATATA_DATA_DIR', './data');
  const baseUrl = read('BATATA_URL').replace(/\/$/, '');
  const host = read('BATATA_SMTP_HOST');
  return {
    port: Number(read('BATATA_PORT', '8080')) || 8080,
    dataDir,
    databasePath: path.join(/* turbopackIgnore: true */ dataDir, 'batata.db'),
    attachmentsDir: path.join(/* turbopackIgnore: true */ dataDir, 'attachments'),
    baseUrl,
    sessionTtl: parseDuration(read('BATATA_SESSION_TTL')) ?? 7 * 24 * 60 * 60 * 1000,
    // Cookies só recebem a marca Secure quando o site é servido por HTTPS,
    // senão o login quebraria em instalações locais via http://.
    secureCookie: parseBool(read('BATATA_SECURE_COOKIE')) ?? baseUrl.startsWith('https://'),
    smtp: host
      ? {
          host,
          user: read('BATATA_SMTP_USER'),
          password: env.BATATA_SMTP_PASSWORD ?? '',
          from: read('BATATA_SMTP_FROM'),
        }
      : null,
  };
}

function parseBool(value: string): boolean | null {
  if (/^(1|t|true)$/i.test(value)) return true;
  if (/^(0|f|false)$/i.test(value)) return false;
  return null;
}

const units: Record<string, number> = { ms: 1, s: 1000, m: 60_000, h: 3_600_000 };

// parseDuration lê uma duração como "12h" ou "1h30m", em milissegundos.
export function parseDuration(value: string): number | null {
  if (!/^(\d+(\.\d+)?(ms|s|m|h))+$/.test(value)) return null;
  return [...value.matchAll(/([\d.]+)(ms|s|m|h)/g)].reduce((total, [, amount, unit]) => total + Number(amount) * units[unit], 0);
}
