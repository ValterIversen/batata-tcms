import { createTransport } from 'nodemailer';

import type { SmtpConfig } from './config.ts';

// Mailer envia um e-mail de texto simples.
export interface Mailer {
  send(to: string, subject: string, body: string): Promise<void>;
}

// timeout limita cada etapa do envio, para um servidor travado não acumular
// conexões.
const timeout = 20_000;

// steps diz em qual etapa o envio parou, para quem está configurando saber o que rever.
const steps: Record<string, string> = {
  ECONNECTION: 'conectar ao SMTP',
  EDNS: 'conectar ao SMTP',
  ESOCKET: 'conectar ao SMTP',
  ETIMEDOUT: 'conectar ao SMTP',
  ETLS: 'iniciar TLS no SMTP',
  EAUTH: 'autenticar no SMTP',
  EENVELOPE: 'endereço recusado pelo SMTP',
};

const addressRe = /^(?:(.*?)\s*<([^<>\s]+@[^<>\s]+)>|([^<>\s]+@[^<>\s]+))$/;

// createMailer prepara o envio por SMTP. O endereço é "servidor" ou
// "servidor:porta" (587 quando a porta não vem), e o remetente, quando vazio, é o
// próprio usuário.
export function createMailer({ host: address, user, password, from }: SmtpConfig): Mailer {
  const [, host, port = '587'] = /^(.*?)(?::(\d+))?$/.exec(address)!;
  if (!host) throw new Error(`servidor SMTP inválido: "${address}"`);
  const sender = addressRe.exec((from || user).trim());
  if (!sender) throw new Error(`remetente inválido "${from || user}": informe BATATA_SMTP_FROM`);
  const fromAddress = sender[2] ?? sender[3];
  const domain = fromAddress.slice(fromAddress.lastIndexOf('@') + 1);
  const local = ['localhost', '127.0.0.1', '[::1]'].includes(host);

  // TLS direto na porta 465 e STARTTLS nas demais, quando o servidor oferece.
  const transport = createTransport({
    host,
    port: Number(port),
    secure: port === '465',
    // A senha nunca vai por uma conexão sem criptografia.
    requireTLS: Boolean(user) && !local,
    auth: user ? { user, pass: password } : undefined,
    // Sem isto, o cliente se apresenta com o nome da máquina, que alguns
    // servidores recusam.
    name: domain,
    connectionTimeout: timeout,
    greetingTimeout: timeout,
    socketTimeout: timeout,
    disableFileAccess: true,
    disableUrlAccess: true,
  });

  return {
    async send(to, subject, body) {
      const recipient = addressRe.exec(to.trim());
      if (!recipient) throw new Error(`destinatário inválido: "${to}"`);
      await transport.sendMail({
        from: { name: (sender[1] ?? '').replace(/^"|"$/g, ''), address: fromAddress },
        to: { name: '', address: recipient[2] ?? recipient[3] },
        subject,
        text: body,
        // O base64 preserva os acentos e evita linhas longas demais.
        textEncoding: 'base64',
        // Evita respostas automáticas, como a de férias.
        headers: { 'Auto-Submitted': 'auto-generated' },
      }).catch((error) => {
        throw new Error(`${steps[error.code] ?? 'enviar pelo SMTP'}: ${error.message}`, { cause: error });
      });
    },
  };
}
