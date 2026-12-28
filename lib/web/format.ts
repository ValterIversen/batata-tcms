import type { Organization } from '../domain/index.ts';

// initials são as letras do avatar.
export function initials(name: string): string {
  const words = name.split(/\s+/).filter(Boolean);
  const [first, last] = [words.at(0), words.length > 1 ? words.at(-1) : ''];
  return [first, last].map((word) => [...word ?? ''][0] ?? '').join('').toUpperCase() || '?';
}

// humanSize formata o tamanho do anexo.
export function humanSize(size: number): string {
  if (size >= 1 << 20) return `${(size / (1 << 20)).toFixed(1)} MB`;
  if (size >= 1 << 10) return `${Math.round(size / (1 << 10))} KB`;
  return `${size} B`;
}

const two = (value: number): string => String(value).padStart(2, '0');

// As datas são guardadas em UTC e exibidas no fuso do servidor (variável TZ).
export const longDate = (at: Date): string => `${two(at.getDate())}/${two(at.getMonth() + 1)}/${at.getFullYear()}`;
export const dateTime = (at: Date): string => `${longDate(at)} ${two(at.getHours())}:${two(at.getMinutes())}`;

const color = (value: string | undefined, fallback: string): string => (/^#[0-9a-f]{6}$/i.test(value ?? '') ? value! : fallback);

export const defaultColors = { primary: '#2563eb', secondary: '#0f172a', accent: '#16a34a' };

// paletteCss monta as variáveis de cor da organização. As cores são validadas de novo
// aqui porque o resultado vai direto para dentro de uma tag <style>.
export function paletteCss(org: Organization | null): string {
  const primary = color(org?.colorPrimary, defaultColors.primary);
  return `:root{--org-primary:${primary};--org-secondary:${color(org?.colorSecondary, defaultColors.secondary)};`
    + `--org-accent:${color(org?.colorAccent, defaultColors.accent)};--on-primary:${textOn(primary)};}`;
}

// textOn escolhe o texto, claro ou escuro, que se lê sobre a cor: numa paleta laranja ou
// amarela, o branco sumiria nos botões.
export function textOn(hex: string): string {
  const [light, dark] = ['#ffffff', '#0f172a'];
  const background = luminance(hex) + 0.05;
  const onLight = (luminance(light) + 0.05) / background;
  const onDark = background / (luminance(dark) + 0.05);
  // O branco é o preferido sempre que passa do contraste mínimo (4,5).
  return onLight >= 4.5 || onLight >= onDark ? light : dark;
}

// luminance é a luminância relativa da WCAG para uma cor #rrggbb.
function luminance(hex: string): number {
  const [red, green, blue] = [1, 3, 5].map((at) => {
    const value = parseInt(hex.slice(at, at + 2), 16) / 255;
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

// isoDate escreve a data como as planilhas a entendem.
export const isoDate = (at: Date): string => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
