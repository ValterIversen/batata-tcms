
export const dynamic = 'force-dynamic';

// GET diz que o servidor está no ar, para o Docker e os monitores.
export const GET = (): Response => new Response('ok');
