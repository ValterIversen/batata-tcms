import { handleApi } from '@/lib/api/index.ts';
import { getApp } from '@/lib/runtime.ts';

export const dynamic = 'force-dynamic';

// A API REST tem as próprias rotas, em lib/api. Aqui só chega o que é dela.
const handle = (request: Request): Promise<Response> => handleApi(getApp(), request);

export { handle as DELETE, handle as GET, handle as PATCH, handle as POST, handle as PUT };
