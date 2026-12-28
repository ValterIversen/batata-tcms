import NextLink from 'next/link';
import type { ComponentProps } from 'react';

// Link troca de tela sem recarregar a página. O Next buscaria de antemão tudo o que
// aparece na tela, e uma lista tem centenas de links.
export const Link = (props: ComponentProps<typeof NextLink>) => <NextLink prefetch={false} {...props} />;
