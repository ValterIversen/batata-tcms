import type { NextConfig } from 'next';

const config: NextConfig = {
  // "npm run dist" separa só o que o servidor usa, para copiar para outra máquina.
  output: process.env.BATATA_DIST ? 'standalone' : undefined,
  // As imagens são anexos e logos servidos como vieram, sem o conversor do Next.
  images: { unoptimized: true },
  outputFileTracingExcludes: { '*': ['node_modules/sharp/**', 'node_modules/@img/**'] },
  poweredByHeader: false,
  experimental: {
    // Liga o forbidden(), que responde 403 com a tela de app/forbidden.tsx.
    authInterrupts: true,
    // O maior anexo tem 100 MB, e a folga cobre os outros campos do formulário.
    serverActions: { bodySizeLimit: '101mb' },
  },
};

export default config;
