import path from 'node:path';

// resourcePath acha um arquivo que acompanha o código, como uma migration ou um
// modelo de texto. BATATA_ROOT é definida por quem sobe o sistema de outra pasta.
export const resourcePath = (...parts: string[]): string =>
  path.join(/* turbopackIgnore: true */ process.env.BATATA_ROOT || process.cwd(), ...parts);
