import en from './locales/en.json' with { type: 'json' };
import ptBR from './locales/pt-BR.json' with { type: 'json' };

// defaultLocale é usado quando o idioma pedido não existe ou uma chave não foi
// traduzida.
export const defaultLocale = 'pt-BR';

const messages: Record<string, Record<string, string>> = { 'pt-BR': ptBR, en };

// supportedLocales lista os idiomas da interface, na ordem em que aparecem nas
// telas.
export const supportedLocales = Object.keys(messages);

// Translate traduz uma chave em um idioma, trocando cada %s e %d pelo argumento
// da vez.
export type Translate = (key: string, ...args: (string | number)[]) => string;

// translator devolve a tradução de um idioma. Sem o texto nele, vale o do idioma
// padrão e, em último caso, a própria chave, que fica visível na tela e denuncia
// o que falta traduzir.
export function translator(locale: string): Translate {
  const own = messages[locale] ?? messages[defaultLocale];
  return (key, ...args) => {
    const message = own[key] ?? messages[defaultLocale][key];
    if (message === undefined) return key;
    if (args.length === 0) return message;
    let next = 0;
    return message.replace(/%[sd%]/g, (verb) => (verb === '%%' ? '%' : String(args[next++] ?? verb)));
  };
}

// resolveLocale escolhe o idioma na ordem: preferência do usuário, padrão da
// organização e, por fim, o cabeçalho Accept-Language do navegador.
export const resolveLocale = (user: string, organization: string, acceptLanguage: string): string =>
  [user, organization, ...parseAcceptLanguage(acceptLanguage)].find((locale) => supportedLocales.includes(locale)) ?? defaultLocale;

// parseAcceptLanguage extrai os idiomas do cabeçalho na ordem em que aparecem,
// levando variantes como "pt" ou "pt-PT" para "pt-BR".
const parseAcceptLanguage = (header: string): string[] =>
  header.split(',').map((part) => {
    const tag = part.split(';')[0].trim();
    if (/^pt(-|$)/i.test(tag)) return 'pt-BR';
    if (/^en(-|$)/i.test(tag)) return 'en';
    return tag;
  });
