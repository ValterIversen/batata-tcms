import { createServer } from 'node:net';

// Um servidor SMTP de mentira: aceita qualquer mensagem e guarda o texto dela.
export function openMailbox(port) {
  const messages = [];
  const server = createServer((socket) => {
    const reply = (line) => socket.write(`${line}\r\n`);
    let rest = '';
    let content = null;
    reply('220 pronto');
    socket.on('data', (chunk) => {
      const lines = (rest + chunk).split('\r\n');
      rest = lines.pop();
      for (const line of lines) {
        if (content && line === '.') {
          // O corpo vem em base64, depois da linha em branco que fecha o cabeçalho.
          const body = content.slice(content.indexOf('')).join('');
          messages.push(Buffer.from(body, 'base64').toString('utf8'));
          content = null;
          reply('250 ok');
        } else if (content) {
          content.push(line);
        } else if (line === 'DATA') {
          content = [];
          reply('354 pode mandar');
        } else if (line === 'QUIT') {
          reply('221 tchau');
          socket.end();
        } else {
          reply('250 ok');
        }
      }
    });
  });
  server.listen(port, '127.0.0.1');
  return { messages, close: () => server.close() };
}
