import { getApp } from '@/lib/runtime.ts';
import { organizationLogo } from '@/lib/store/index.ts';

export const dynamic = 'force-dynamic';

// GET entrega a logo da organização, que aparece até na tela de entrada.
export function GET(): Response {
  const logo = organizationLogo(getApp().db);
  if (!logo) return new Response(null, { status: 404 });
  return new Response(logo.data as BodyInit, {
    headers: { 'Content-Type': logo.mime || 'application/octet-stream', 'Cache-Control': 'no-cache' },
  });
}
