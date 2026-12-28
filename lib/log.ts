// Logger escreve uma linha por acontecimento, com os detalhes em chave=valor.
export interface Logger {
  info(message: string, details?: Record<string, unknown>): void;
  warn(message: string, details?: Record<string, unknown>): void;
  error(message: string, details?: Record<string, unknown>): void;
}

const format = (value: unknown): string => {
  const text = value instanceof Error ? (value.stack ?? value.message) : String(value);
  return /[\s"=]/.test(text) ? JSON.stringify(text) : text;
};

const write = (level: string) => (message: string, details: Record<string, unknown> = {}) => {
  const fields = { time: new Date().toISOString(), level, msg: message, ...details };
  console.log(Object.entries(fields).map(([key, value]) => `${key}=${format(value)}`).join(' '));
};

export const consoleLogger: Logger = { info: write('INFO'), warn: write('WARN'), error: write('ERROR') };
