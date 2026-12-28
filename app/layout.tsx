import type { Metadata } from 'next';
import type { ReactNode } from 'react';

import './globals.css';
import { Theme } from '@/components/client/effects.tsx';
import { paletteCss } from '@/lib/web/format.ts';
import { loadViewer } from '@/lib/web/page.ts';

// Toda tela depende de quem está vendo.
export const dynamic = 'force-dynamic';

export const metadata: Metadata = { icons: '/favicon.svg' };

// themeScript resolve o tema "automático" antes da primeira pintura, evitando o flash
// branco para quem usa tema escuro no sistema.
const themeScript = `(function(){try{var t=document.documentElement.dataset.themePref||'system';`
  + `var d=t==='dark'||(t==='system'&&window.matchMedia('(prefers-color-scheme: dark)').matches);`
  + `document.documentElement.setAttribute('data-theme',d?'dark':'light');}catch(e){}})();`;

export default async function RootLayout({ children }: { children: ReactNode }) {
  const { org, user, locale } = await loadViewer();
  const theme = user?.theme ?? 'system';
  return (
    <html lang={locale} data-theme-pref={theme} data-theme="light" suppressHydrationWarning>
      <head>
        <style dangerouslySetInnerHTML={{ __html: paletteCss(org) }} />
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body>
        <Theme preference={theme} />
        {children}
      </body>
    </html>
  );
}
