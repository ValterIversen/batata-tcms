import fs from 'node:fs';
import type { Writable } from 'node:stream';

import { loadConfig, type Config } from './config.ts';
import { NotFoundError } from './domain/index.ts';
import { createMailer } from './mail.ts';
import { resourcePath } from './root.ts';
import { createRuntime } from './runtime.ts';
import { recoverAccess } from './service/index.ts';
import * as store from './store/index.ts';

const usage = `Batata TCMS

Uso:
  batata                           Sobe o servidor
  batata reset-password            Lista as contas desta instalação
  batata reset-password <e-mail>   Gera uma senha temporária para a conta
  batata backup <arquivo>          Salva o banco e os anexos em um .tar.gz ("-" para a saída padrão)
  batata test-email <e-mail>       Envia uma mensagem de teste com o SMTP configurado
  batata version                   Mostra a versão

O banco usado é o de BATATA_DATA_DIR (padrão: ./data).
`;

export const version = (): string => JSON.parse(fs.readFileSync(resourcePath('package.json'), 'utf8')).version;

// Command devolve false quando os argumentos não servem.
type Command = (args: string[], out: Writable) => false | void | Promise<false | void>;

const commands: Record<string, Command> = {
  version: (_, out) => void out.write(`${version()}\n`),
  help: (_, out) => void out.write(usage),
  'reset-password': (args, out) => (args.length > 1 ? false : resetPassword(loadConfig(), args[0], out)),
  backup: (args, out) => (args.length !== 1 ? false : backup(loadConfig(), args[0], out)),
  'test-email': (args, out) => (args.length !== 1 ? false : testEmail(loadConfig(), args[0], out)),
};
const aliases: Record<string, string> = { '--version': 'version', '-v': 'version', '--help': 'help', '-h': 'help' };

// runCommand executa um comando e devolve o código de saída do processo.
export async function runCommand([name, ...args]: string[], out: Writable, err: Writable): Promise<number> {
  const key = aliases[name] ?? name;
  if (!Object.hasOwn(commands, key)) {
    err.write(`comando desconhecido: ${name}\n\n${usage}`);
    return 2;
  }
  try {
    if ((await commands[key](args, out)) !== false) return 0;
    err.write(usage);
    return 2;
  } catch (error) {
    err.write(`erro: ${error instanceof Error ? error.message : error}\n`);
    return 1;
  }
}

// resetPassword recupera o acesso de uma conta. Sem e-mail, lista as contas, já que quem
// perdeu a senha às vezes também não lembra com qual e-mail entrava.
async function resetPassword(config: Config, email: string | undefined, out: Writable): Promise<void> {
  requireDatabase(config);
  // Um SMTP mal configurado não pode impedir de recuperar o acesso.
  const { app } = createRuntime({ ...config, smtp: null });
  try {
    if (!email) return listAccounts(app.db, out);
    const { user, password } = await recoverAccess(app, email).catch((error) => {
      if (!(error instanceof NotFoundError)) throw error;
      throw new Error(`nenhuma conta com o e-mail ${email}; rode "batata reset-password" para ver a lista`);
    });
    out.write(`Conta:            ${user.name} (${user.email})\nSenha temporária: ${password}\nA troca é obrigatória no próximo login.\n`);
    if (!user.active) out.write('Atenção: a conta está desativada. O Root precisa reativá-la em Usuários.\n');
    if (config.smtp && (user.twoFactor || store.getOrganization(app.db)?.requireTwoFactor)) {
      out.write('Depois da senha, o sistema pede o código enviado por e-mail. Se a pessoa não\n'
        + 'recebe mais nesse endereço, suba o sistema sem BATATA_SMTP_HOST para trocá-lo:\n'
        + 'enquanto isso, só a senha é pedida.\n');
    }
  } finally {
    app.db.close();
  }
}

function listAccounts(db: store.Db, out: Writable): void {
  const users = store.listUsers(db);
  if (users.length === 0) {
    out.write('Nenhuma conta ainda: abra o sistema no navegador para fazer a configuração inicial.\n');
    return;
  }
  const rows = users.map((user) => [user.email, user.name, `${user.isRoot ? 'Root' : 'Usuário'}${user.active ? '' : ' (desativado)'}`]);
  rows.unshift(['E-MAIL', 'NOME', 'TIPO']);
  const [first, second] = [0, 1].map((column) => Math.max(...rows.map((row) => row[column].length)) + 2);
  for (const [email, name, kind] of rows) out.write(`${email.padEnd(first)}${name.padEnd(second)}${kind}\n`);
  out.write('\nPara redefinir: batata reset-password <e-mail>\n');
}

// testEmail envia uma mensagem com o SMTP do ambiente. Assim o erro do servidor aparece
// na hora de configurar, e não quando alguém espera pelo código.
async function testEmail({ smtp }: Config, to: string, out: Writable): Promise<void> {
  if (!smtp) throw new Error('o envio de e-mails está desligado; configure BATATA_SMTP_HOST');
  await createMailer(smtp).send(to, 'Teste do Batata TCMS', 'O envio de e-mails do Batata TCMS está funcionando.\n');
  out.write(`Mensagem enviada para ${to}. Confira se chegou, inclusive no spam.\n`);
}

// requireDatabase falha quando o banco não existe. Abrir criaria um novo, e isso só
// esconderia um BATATA_DATA_DIR errado.
function requireDatabase({ databasePath }: Config): void {
  if (!fs.existsSync(databasePath)) throw new Error(`nenhum banco em ${databasePath}; confira BATATA_DATA_DIR`);
}

// backup salva uma cópia dos dados com o servidor no ar. O destino "-" serve para tirar o
// arquivo de dentro do container.
async function backup(config: Config, target: string, out: Writable): Promise<void> {
  requireDatabase(config);
  if (target === '-') return store.backup(config.databasePath, config.attachmentsDir, out, false);

  // O arquivo guarda senhas cifradas e dados do time: só o dono lê. O "wx" evita
  // sobrescrever um backup anterior.
  const file = fs.openSync(target, 'wx', 0o600);
  try {
    await store.backup(config.databasePath, config.attachmentsDir, fs.createWriteStream('', { fd: file }));
  } catch (error) {
    fs.rmSync(target, { force: true });
    throw error;
  }
  out.write(`Backup salvo em ${target}\n`);
}
