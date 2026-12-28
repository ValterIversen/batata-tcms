import type { Translate } from '../i18n/index.ts';

// flashCookie leva a mensagem de uma ação para a tela seguinte. Só a chave de tradução
// trafega, então o idioma é resolvido na hora de exibir. Quem mostra a mensagem apaga o
// cookie no navegador.
export const flashCookie = 'batata_flash';

export interface Flash {
  kind: 'success' | 'error';
  message: string;
}

export function readFlash(value: string | undefined, t: Translate): Flash | null {
  const [kind, key, count] = value?.split('|') ?? [];
  if (!key) return null;
  return { kind: kind === 'error' ? 'error' : 'success', message: count ? t(key, count) : t(key) };
}
