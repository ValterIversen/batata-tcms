import assert from 'node:assert/strict';
import fs from 'node:fs';
import net from 'node:net';
import path from 'node:path';
import { test } from 'node:test';

import { hashPassword, temporaryPassword, verifyPassword } from '../../lib/auth.ts';
import { loadConfig, parseDuration } from '../../lib/config.ts';
import { FileStorage, FileTooLargeError } from '../../lib/files.ts';
import { plainText } from '../../lib/htmltext.ts';
import { defaultLocale, resolveLocale, supportedLocales, translator } from '../../lib/i18n/index.ts';
import en from '../../lib/i18n/locales/en.json' with { type: 'json' };
import ptBR from '../../lib/i18n/locales/pt-BR.json' with { type: 'json' };
import { createMailer } from '../../lib/mail.ts';
import { tempDir } from '../helpers.ts';

test('senhas', async () => {
  const hash = await hashPassword('senha-secreta-123');
  assert.ok(await verifyPassword('senha-secreta-123', hash));
  assert.ok(!(await verifyPassword('senha-errada', hash)));
  assert.notEqual(await hashPassword('senha-secreta-123'), hash, 'cada resumo tem o próprio sal');
  // Um resumo gravado pela versão em Go continua valendo.
  assert.ok(await verifyPassword('senha', '$argon2id$v=19$m=19456,t=2,p=1$4W5UNKNR8QYNZ/Hqo1Ecrw$Z91t8G5E31R6NmLEfyLnQgzyVmBoL4nkt51yidgHLU4'));
  for (const broken of ['', 'texto-qualquer', '$argon2id$v=19$m=1024$abc']) assert.ok(!(await verifyPassword('x', broken)), broken);
  assert.equal(temporaryPassword().length, 12);
  assert.notEqual(temporaryPassword(), temporaryPassword());
});

test('configuração', () => {
  const config = loadConfig({ BATATA_URL: 'https://tcms.empresa.com/', BATATA_SMTP_HOST: '', BATATA_SESSION_TTL: '1h30m' });
  assert.partialDeepStrictEqual(config, { port: 8080, baseUrl: 'https://tcms.empresa.com', secureCookie: true, smtp: null, sessionTtl: 5_400_000 });
  assert.equal(loadConfig({}).secureCookie, false);
  assert.deepEqual([parseDuration('12h'), parseDuration('12'), parseDuration('')], [43_200_000, null, null]);
});

test('anexos em disco', async () => {
  const dir = tempDir();
  const storage = new FileStorage(path.join(dir, 'anexos'));
  const { key, size } = await storage.save([Buffer.from('conteúdo do print')], 'print da tela.PNG');
  assert.equal(size, Buffer.byteLength('conteúdo do print'));
  // A extensão fica, em minúsculas; o nome original não toca o disco.
  assert.match(key, /^[0-9a-f]{2}\/[0-9a-f]{32}\.png$/);
  assert.equal(fs.readFileSync(storage.path(key)!, 'utf8'), 'conteúdo do print');
  for (const [name, ext] of Object.entries({ 'video.webm': '.webm', semextensao: '', 'a.tar.gz': '.gz', 'e.p!g': '', 'l.extensaolonga': '' })) {
    assert.equal(path.extname((await storage.save([], name)).key), ext, name);
  }

  await assert.rejects(storage.save([Buffer.alloc(6), Buffer.alloc(6)], 'grande.bin', 10), FileTooLargeError);
  const files = fs.readdirSync(dir, { recursive: true }).map(String);
  assert.ok(!files.some((name) => name.endsWith('.bin')), 'o que passou do limite não fica no disco');

  // Um arquivo fora da pasta de anexos não pode ser alcançado.
  fs.writeFileSync(path.join(dir, 'segredo.txt'), 'segredo');
  for (const escaping of ['../segredo.txt', '..%2Fsegredo.txt', 'ab/../../segredo.txt']) assert.equal(storage.path(escaping), null, escaping);

  storage.delete(key);
  storage.delete(key); // apagar de novo não é erro
  assert.equal(storage.path(key), null);
});

test('os idiomas têm as mesmas chaves', () => {
  assert.deepEqual(Object.keys(en).sort(), Object.keys(ptBR).sort());
  // E cada tradução recebe os mesmos argumentos.
  const verbs = (text: string) => text.match(/%[sd]/g)?.length ?? 0;
  for (const [key, text] of Object.entries(ptBR)) assert.equal(verbs(en[key as keyof typeof en]), verbs(text), key);
});

test('tradução', () => {
  const t = translator('pt-BR');
  assert.equal(t('login.submit'), 'Entrar');
  assert.equal(t('dashboard.welcome', 'Valter'), 'Olá, Valter');
  assert.equal(t('chave.inexistente'), 'chave.inexistente');
  assert.equal(translator('fr')('login.submit'), 'Entrar');
  assert.deepEqual(supportedLocales, ['pt-BR', 'en']);
});

test('escolha do idioma', () => {
  const header = 'en-US,en;q=0.9';
  assert.equal(resolveLocale('en', 'pt-BR', header), 'en');
  assert.equal(resolveLocale('', 'pt-BR', header), 'pt-BR');
  assert.equal(resolveLocale('', '', header), 'en');
  assert.equal(resolveLocale('', '', 'pt-PT,pt;q=0.9'), 'pt-BR');
  assert.equal(resolveLocale('', '', ''), defaultLocale);
});

test('do HTML para texto', () => {
  for (const [raw, want, images = false] of [
    ['', ''],
    ['<p>Abrir&nbsp;o carrinho</p>\r\n<p>Aplicar o <strong>cupom</strong>  de\n10%</p>', 'Abrir o carrinho\nAplicar o cupom de 10%'],
    ['<p>Um</p><p>&nbsp;</p><p></p><p>Dois</p><p>&nbsp;</p>', 'Um\n\nDois'],
    ['Um<br />Dois<br><br/>Três<BR>', 'Um\nDois\n\nTrês'],
    ['Clique em <b>Salvar</b>, <i>depois</i> em<u> Fechar</u>.', 'Clique em Salvar, depois em Fechar.'],
    ['Confira:<ul>\n<li>frete</li>\n<li><p>desconto</p></li><li></li></ul>e feche', 'Confira:\n- frete\n- desconto\ne feche'],
    ['<ol><li>Entrar</li><li>Pagar<ul><li>Pix</li><li>Cartão</li></ul></li><li>Sair</li></ol>', '1. Entrar\n2. Pagar\n  - Pix\n  - Cartão\n3. Sair'],
    ['<ol start="4"><li><p>Quatro</p><p>ainda o quatro</p></li><li>Cinco</li></ol>', '4. Quatro\n  ainda o quatro\n5. Cinco'],
    [
      '<table><tbody><tr><th>Cupom</th><th>Desconto</th></tr>\n<tr><td><p>VERAO</p></td><td>10%<br>no pix</td></tr></tbody></table><p>Fim</p>',
      'Cupom | Desconto\nVERAO | 10% no pix\nFim',
    ],
    ['<p>Tela: <img src="data:image/png;base64,AAAA" /></p>', 'Tela: [img]', true],
    [
      'Abra a <a href="https://loja.test/sacola">sacola</a> em <a href="https://loja.test/">loja.test</a> ou <a href="#topo">volte</a>',
      'Abra a sacola (https://loja.test/sacola) em loja.test ou volte',
    ],
    ['<pre>{\n  "cupom": 1\n}</pre>', '{\n  "cupom": 1\n}'],
    ['<p>Se total &lt; 10 &amp;&amp; frete &gt; 0, use &lt;b&gt;</p>', 'Se total < 10 && frete > 0, use <b>'],
    [
      'Abrir o site\n\n\n\nInformar <usuario> e <senha>\n  {"a": 1} \ntotal < 10 &amp; frete',
      'Abrir o site\n\nInformar <usuario> e <senha>\n  {"a": 1}\ntotal < 10 & frete',
    ],
    ['<p>Informar <Usuario> e sair</p>', 'Informar <Usuario> e sair'],
    [
      '<!--[if gte mso 9]><xml>lixo</xml><![endif]--><style>p { color: red }</style><p class="MsoNormal">Texto<o:p></o:p></p>',
      'Texto',
    ],
    ['<p>Um<div>Dois<script>alert(1)', 'Um\nDois'],
    ['Um</ul></li></ol></td></p></table>Dois', 'Um\n\nDois'],
    ['<p>\ufeff\u200bCupom\x0b vencido\x02</p>', 'Cupom vencido'],
    ['\ufeffCupom\x02\u00a0vencido', 'Cupom vencido'],
    ['<p>x <5 e y< 3</p>', 'x <5 e y< 3'],
  ] as [string, string, boolean?][]) assert.deepEqual(plainText(raw), { text: want, images }, raw);
});

// O texto vem de um arquivo enviado: marcação aninhada demais não pode derrubar o
// servidor nem demorar.
test('HTML muito aninhado', () => {
  const depth = 200_000;
  assert.equal(plainText(`${'<div><b>'.repeat(depth)}fundo${'</b></div>'.repeat(depth)}`).text, 'fundo');
  const { text } = plainText('<ul><li>x'.repeat(depth));
  assert.equal(text.split('- x').length - 1, depth);
  assert.ok(text.length <= 20 * depth);
});

test('envio de e-mail', async () => {
  // Um servidor SMTP de mentira, que guarda a saudação e a mensagem.
  let greeting = '';
  let message = '';
  const server = net.createServer((socket) => {
    let buffer = '';
    let inData = false;
    const reply = (line: string) => socket.write(`${line}\r\n`);
    reply('220 pronto');
    socket.on('data', (chunk) => {
      buffer += chunk;
      for (let end = buffer.indexOf('\r\n'); end >= 0; end = buffer.indexOf('\r\n')) {
        const line = buffer.slice(0, end);
        buffer = buffer.slice(end + 2);
        if (inData) {
          if (line === '.') { inData = false; reply('250 ok'); } else message += `${line}\r\n`;
        } else if (line.startsWith('EHLO')) { greeting = line; reply('250 ok'); }
        else if (line === 'DATA') { inData = true; reply('354 pode mandar'); }
        else if (line === 'QUIT') { reply('221 tchau'); socket.end(); }
        else reply('250 ok');
      }
    });
  });
  await new Promise<void>((resolve) => { server.listen(0, '127.0.0.1', resolve); });
  const { port } = server.address() as net.AddressInfo;
  try {
    const mailer = createMailer({ host: `127.0.0.1:${port}`, user: '', password: '', from: 'Batata TCMS <tcms@exemplo.com>' });
    const body = `Olá, João.\n${'linha comprida '.repeat(20)}`;
    await mailer.send('joao@exemplo.com', 'Recuperação de senha', body);
    assert.equal(greeting, 'EHLO exemplo.com');
    const [head, content] = message.split('\r\n\r\n');
    assert.match(head, /^To: <?joao@exemplo\.com>?$/m);
    assert.match(head, /^Message-ID: <.*@exemplo\.com>$/im);
    assert.match(head, /^Subject: =\?UTF-8\?/m);
    assert.equal(Buffer.from(content, 'base64').toString(), body.replace('\n', '\r\n'));
  } finally {
    server.close();
  }
});

test('o remetente errado aparece ao subir', () => {
  const smtp = { host: 'smtp.exemplo.com', user: 'apikey', password: 'x', from: '' };
  assert.throws(() => createMailer(smtp), /BATATA_SMTP_FROM/);
  createMailer({ ...smtp, user: 'tcms@exemplo.com' });
});
