import { expect, test } from '@playwright/test';
import { openMailbox } from './correio.js';

// A jornada inteira de um time, na ordem em que ela acontece: instalar, escrever
// casos, executar, abrir bug e entregar o relatório.
test.describe.configure({ mode: 'serial' });

const email = 'root@batata.test';
const password = 'senha-super-secreta';

let page;
let mailbox;
const problems = [];

test.beforeAll(async ({ browser }) => {
  mailbox = openMailbox(process.env.E2E_SMTP_PORT);
  page = await browser.newPage();
  page.on('pageerror', (error) => problems.push(`${page.url()}: ${error.message}`));
  page.on('response', (response) => {
    if (response.status() >= 500) problems.push(`${response.status()} em ${response.url()}`);
  });
  page.on('dialog', (dialog) => dialog.accept());
});

test.afterAll(() => {
  mailbox.close();
  expect(problems, 'erros de JavaScript ou do servidor').toEqual([]);
});

test('instala e aplica a paleta da organização', async () => {
  await page.goto('/');
  await expect(page).toHaveURL(/\/setup$/);
  await page.getByLabel('Nome da organização').fill('Batata QA');
  await page.locator('[name=color_primary]').first().evaluate((input) => {
    input.value = '#7c3aed';
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
  await page.locator('[name=root_name]').fill('Ana Prado');
  await page.locator('[name=root_email]').fill(email);
  await page.locator('[name=root_password]').fill(password);
  await page.getByRole('button', { name: 'Criar organização' }).click();

  await expect(page.getByText('Organização criada')).toBeVisible();
  const primary = await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--org-primary'));
  expect(primary.trim()).toBe('#7c3aed');
});

test('segue o tema escuro do sistema', async () => {
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await page.emulateMedia({ colorScheme: 'light' });
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
});

test('cria projeto, suíte e casos', async () => {
  await page.goto('/projects/new');
  await page.locator('[name=key]').fill('LOJA');
  await page.locator('[name=name]').fill('Loja virtual');
  await page.locator('main button[type=submit]').click();

  await page.getByRole('link', { name: 'Casos de teste', exact: true }).first().click();
  await page.getByTitle('Nova suíte').click();
  await page.locator('#new-suite [name=name]').fill('Pedidos');
  await page.locator('#new-suite').getByRole('button', { name: 'Criar' }).click();
  await expect(page.locator('aside').getByRole('link', { name: /Pedidos/ })).toBeVisible();

  // O menu de ações é um só para a árvore toda e segue a suíte clicada.
  await page.getByRole('button', { name: 'Ações: Pedidos' }).click();
  await page.getByLabel('Nova subsuíte').fill('Troca');
  await page.locator('#suite-menu').getByRole('button', { name: 'Criar' }).click();
  await page.getByRole('button', { name: 'Ações: Troca' }).click();
  await page.getByLabel('Renomear').fill('Trocas');
  await page.locator('#suite-menu').getByRole('button', { name: 'Salvar' }).click();
  await page.getByRole('button', { name: 'Abrir ou fechar Pedidos' }).click();
  await expect(page.locator('aside').getByRole('link', { name: /Trocas/ })).toBeHidden();
  await page.getByRole('button', { name: 'Abrir ou fechar Pedidos' }).click();
  await page.getByRole('button', { name: 'Ações: Trocas' }).click();
  await page.locator('#suite-menu').getByRole('button', { name: 'Excluir' }).click();
  await expect(page.locator('aside').getByRole('link', { name: /Trocas/ })).toHaveCount(0);

  for (const title of ['Fechar pedido com Pix', 'Cancelar pedido pago']) {
    await page.getByRole('link', { name: 'Novo caso' }).first().click();
    await page.locator('[name=title]').fill(title);
    await page.locator('[name=step_action]').first().fill('Abrir o carrinho');
    await page.locator('[name=step_expected]').first().fill('O carrinho aparece');

    // A primeira tag é nova; no segundo caso ela já é sugerida, mesmo sem acento.
    const tags = page.getByRole('combobox', { name: 'Tags' });
    if (title === 'Fechar pedido com Pix') {
      await tags.pressSequentially('promoção');
      await expect(page.getByText('Tag nova: “promoção”')).toBeVisible();
      await page.keyboard.press('Escape');
    } else {
      await tags.pressSequentially('promoca');
      await page.keyboard.press('ArrowDown');
      await page.keyboard.press('Enter');
      await expect(tags).toHaveValue('promoção, ');
    }

    await page.locator('main form button[type=submit]').first().click();
    await expect(page.getByRole('heading', { name: title }).first()).toBeVisible();
    await page.getByRole('link', { name: 'Casos de teste', exact: true }).first().click();
  }

  // Marca os dois como prontos de uma vez.
  await page.getByLabel('Selecionar todos desta página').check();
  await page.getByRole('button', { name: 'Marcar como prontos' }).click();
  await expect(page.locator('main .badge').getByText('Pronto', { exact: true })).toHaveCount(2);
});

test('importa casos de uma planilha e do TestLink como rascunho', async () => {
  await page.getByRole('link', { name: 'Importar' }).click();
  const verPrevia = async (campo, arquivo) => {
    const formulario = page.locator('form').filter({ has: page.getByLabel(campo) });
    await formulario.getByLabel(campo).setInputFiles(arquivo);
    await formulario.getByRole('button', { name: 'Ver prévia' }).click();
  };
  const planilha = (title) => ({
    name: 'casos.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(`Suíte;Título;Tags;Passos;Resultado esperado\nCheckout / Cupom;${title};cupom;1. Aplicar o cupom;1. O cupom é recusado\n`),
  });

  // Sem título, a prévia aponta a linha e não deixa importar.
  await verPrevia('Arquivo CSV', planilha(''));
  await expect(page.getByRole('main').getByRole('alert')).toContainText('Linha 2');

  await verPrevia('Arquivo CSV', planilha('Recusar cupom vencido'));
  await page.getByRole('button', { name: 'Importar 1 caso(s)' }).click();
  await expect(page.getByRole('link', { name: 'Recusar cupom vencido' })).toBeVisible();

  await page.getByRole('link', { name: 'Importar' }).click();
  await verPrevia('Arquivo XML do TestLink', {
    name: 'cupom.testsuite-deep.xml',
    mimeType: 'text/xml',
    buffer: Buffer.from(`<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="Checkout"><testsuite name="Cupom">
<testcase internalid="7" name="Recusar cupom de outra loja"><externalid><![CDATA[7]]></externalid>
<steps><step><actions><![CDATA[<p>Aplicar o cupom</p>]]></actions><expectedresults><![CDATA[<p>O cupom &eacute; recusado</p>]]></expectedresults></step></steps>
<keywords><keyword name="migrados"/></keywords></testcase>
</testsuite></testsuite>`),
  });
  await page.getByRole('button', { name: 'Importar 1 caso(s)' }).click();
  await page.getByRole('link', { name: 'Recusar cupom de outra loja' }).click();
  await expect(page.locator('main')).toContainText('O cupom é recusado');
  await expect(page.locator('main .badge').getByText('migrados')).toBeVisible();
});

test('monta o plano e a run, e executa pelo teclado', async () => {
  await page.getByRole('link', { name: 'Planos de teste' }).click();
  await page.getByRole('link', { name: 'Novo plano' }).first().click();
  await page.locator('[name=name]').fill('Regressivo');
  await page.locator('main button[type=submit]').click();
  await page.locator('#case-filter select[name=suite]').selectOption({ label: 'Pedidos' });
  await page.locator('#case-filter button[type=submit]').click();
  await expect(page.locator('main').getByText('LOJA-2')).toBeVisible();

  await page.getByRole('link', { name: 'Runs' }).click();
  await page.getByRole('link', { name: 'Nova run' }).first().click();
  await page.locator('[name=name]').fill('Versão 3.2');
  await page.getByLabel('Ana Prado').check();
  await page.locator('main button[type=submit]').click();
  await page.locator('[name=plan_id]').selectOption({ label: /Regressivo/.source });
  await page.locator('#add-plan button[type=submit]').click();
  await page.getByRole('button', { name: 'Nova execução' }).click();

  await expect(page.locator('h3').filter({ hasText: 'Fechar pedido com Pix' })).toBeVisible();
  // Segurar a tecla marca um caso só: a repetição não pode cair no seguinte.
  await page.keyboard.down('p');
  await expect(page.locator('h3').filter({ hasText: 'Cancelar pedido pago' })).toBeVisible();
  await page.keyboard.down('p');
  await page.keyboard.up('p');
  await page.waitForTimeout(500);
  await expect(page.getByText('1/2')).toBeVisible();
  await page.keyboard.press('f');
  await expect(page.getByText('2/2')).toBeVisible();
});

test('abre o bug a partir da falha e encerra a execução', async () => {
  await page.getByRole('link', { name: /Cancelar pedido pago/ }).click();
  await page.getByRole('link', { name: 'Criar bug' }).click();
  await expect(page.locator('[name=steps]')).toHaveValue(/Abrir o carrinho/);
  await page.locator('[name=title]').fill('Pedido pago não cancela');
  await page.locator('[name=assignee_id]').selectOption({ label: 'Ana Prado' });
  await page.locator('[name=files]').setInputFiles({
    name: 'tela.png',
    mimeType: 'image/png',
    buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64'),
  });
  await page.locator('main form button[type=submit]').first().click();
  await expect(page.getByText('LOJA-B1').first()).toBeVisible();
  await expect(page.getByRole('img', { name: 'tela.png' })).toBeVisible();

  // A correção chega, o reteste falha, e o histórico conta as duas coisas.
  await page.locator('[name=fixed_version]').fill('3.2.1');
  await page.getByRole('button', { name: 'Resolvido' }).click();
  await expect(page.getByRole('button', { name: 'Falhou: reabrir' })).toBeVisible();
  await page.locator('[name=note]').fill('Continua sem cancelar');
  await page.getByRole('button', { name: 'Falhou: reabrir' }).click();
  await expect(page.locator('li').filter({ hasText: 'Reaberto' })).toContainText('Continua sem cancelar');

  await page.goto('/');
  await page.getByRole('link', { name: /Versão 3.2/ }).click();
  await page.getByRole('button', { name: 'Encerrar execução' }).click();
  await expect(page.getByRole('button', { name: /Passou/ })).toHaveCount(0);
  await page.getByRole('link', { name: 'Bug report' }).click();
  await expect(page.getByText('Pedido pago não cancela').first()).toBeVisible();
});

test('documenta o módulo, e a página aparece no caso da mesma tag', async () => {
  await page.goto('/projects/1/docs');
  await page.getByRole('link', { name: 'Modelo de módulo' }).click();
  await expect(page.locator('[name=body]')).toHaveValue(/RN-01/);
  await page.locator('[name=title]').fill('Checkout');
  await page.getByRole('button', { name: 'Publicar' }).click();
  await expect(page.locator('#rn-01')).toBeVisible();

  // Uma página dentro da outra, escrita com os botões e com uma imagem colada.
  await page.getByRole('button', { name: 'Ações' }).click();
  await page.getByRole('link', { name: 'Nova página dentro desta' }).click();
  await page.locator('[name=title]').fill('Cupom');
  const body = page.locator('[name=body]');
  await body.fill('Um por pedido');
  await body.selectText();
  await page.getByRole('button', { name: 'Negrito' }).click();
  await expect(body).toHaveValue('**Um por pedido**');
  await body.press('End');
  await body.press('Enter');
  await body.evaluate((input) => {
    const clipboardData = new DataTransfer();
    clipboardData.items.add(new File(['imagem'], 'tela.png', { type: 'image/png' }));
    input.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
  });
  await expect(body).toHaveValue(/!\[tela\.png\]\(\/attachments\/\d+\)$/);
  await body.pressSequentially(' e segue');
  await expect(body).toHaveValue(/!\[tela\.png\]\(\/attachments\/\d+\) e segue$/);
  // Desfazer e refazer passam pela imagem sem embaralhar o texto.
  const written = await body.inputValue();
  for (let i = 0; i < 3; i++) await body.press('ControlOrMeta+z');
  await expect(body).toHaveValue('Um por pedido');
  for (let i = 0; i < 3; i++) await body.press('ControlOrMeta+Shift+z');
  await expect(body).toHaveValue(written);
  await page.getByRole('button', { name: 'Ver como fica' }).click();
  await expect(page.locator('[data-doc-preview] strong')).toHaveText('Um por pedido');
  await page.getByRole('combobox', { name: 'Tags' }).pressSequentially('cup');
  await page.getByRole('option', { name: 'cupom' }).click();
  await page.getByRole('button', { name: 'Publicar' }).click();
  await expect(page.getByRole('navigation', { name: 'Páginas' }).getByRole('link', { name: 'Cupom' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Checkout');

  await page.getByRole('link', { name: 'Casos de teste: 1' }).click();
  await page.getByRole('link', { name: 'Recusar cupom vencido' }).click();
  await page.locator('main').getByRole('link', { name: 'Cupom', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Cupom', level: 2 })).toBeVisible();

  // A regra muda no sistema. As datas vão até o segundo, e o caso precisa ter
  // sido escrito antes da mudança para receber o aviso.
  await page.waitForTimeout(1000);
  await page.locator('main').getByRole('link', { name: 'Editar', exact: true }).click();
  const systemVersion = page.locator('[name=system_version]');
  await expect(systemVersion).toBeHidden();
  await page.getByLabel('O sistema passou a funcionar de outro jeito').check();
  await expect(systemVersion).toBeVisible();
  await systemVersion.fill('2.0.0');
  await page.locator('[name=body]').fill('- **RN-01** Dois cupons por pedido');
  await page.getByRole('button', { name: 'Publicar' }).click();
  await expect(page.getByText('Diga o que mudou no sistema')).toBeVisible();
  await expect(systemVersion).toHaveValue('2.0.0');
  await page.locator('[name=note]').fill('Agora são dois cupons por pedido');
  await page.getByRole('button', { name: 'Publicar' }).click();
  await expect(page.getByRole('link', { name: 'Mudou no sistema em 2.0.0' })).toBeVisible();

  // O caso escrito antes da mudança avisa, até alguém conferir.
  await page.getByRole('link', { name: 'Casos de teste: 1' }).click();
  await page.getByRole('link', { name: 'Recusar cupom vencido' }).click();
  await expect(page.locator('main')).toContainText('mudou em 2.0.0');
  await page.getByRole('button', { name: 'Continua certo' }).click();
  await expect(page.getByText('Caso conferido.')).toBeVisible();
  await expect(page.locator('main')).not.toContainText('mudou em 2.0.0');

  await page.goto('/projects/1/docs/changes');
  await expect(page.locator('main')).toContainText('Agora são dois cupons por pedido');
  // A página não tinha regra numerada: a RN-01 entra com a mudança.
  await page.getByRole('link', { name: 'RN-01 nova' }).click();
  await expect(page.getByRole('heading', { name: 'Como a RN-01 mudou' })).toBeVisible();
  await expect(page.locator('main ins')).toContainText('Dois cupons por pedido');
});

test('recebe os resultados do CI pela API', async ({ request }) => {
  await page.goto('/account/tokens');
  await page.locator('[name=name]').fill('CI');
  await page.locator('main button[type=submit]').first().click();
  const token = await page.locator('main code').filter({ hasText: /^batata_/ }).innerText();

  const response = await request.post('/api/v1/projects/LOJA/results', {
    headers: { Authorization: `Bearer ${token}` },
    data: { run: 'CI main', close: true, results: [{ case: 'LOJA-1', status: 'passed' }] },
  });
  expect(response.ok(), await response.text()).toBeTruthy();
  expect((await response.json()).applied).toBe(1);

  await page.goto('/projects/1/reports');
  await expect(page.locator('main')).toContainText('100%');
  await expect(page.locator('tr').filter({ has: page.getByRole('link', { name: 'Ana Prado' }) })).toContainText('1');
  await page.locator('[name=period]').selectOption('1m');
  await page.getByRole('button', { name: 'Aplicar' }).click();
  await expect(page.getByRole('listitem').filter({ hasText: 'Registrados' }).last()).toBeVisible();
});

// signOutAndIn espera a tela de entrada, porque a tela anterior também pode ter um campo de
// e-mail.
async function signOutAndIn() {
  await page.getByRole('button', { name: 'Sair' }).click();
  await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible();
  await page.locator('[name=email]').fill(email);
  await page.locator('[name=password]').fill(password);
  await page.getByRole('button', { name: 'Entrar' }).click();
}

test('sai e entra de novo', async () => {
  await signOutAndIn();
  await expect(page.getByRole('heading', { name: 'Olá, Ana' })).toBeVisible();
});

test('liga a confirmação em duas etapas e entra com o código do e-mail', async () => {
  const typeCode = async (button) => {
    await expect(page.getByText('Enviamos um código de 6 números')).toBeVisible();
    await page.getByLabel('Código').fill(mailbox.messages.at(-1).match(/^\d{6}$/m)[0]);
    await page.getByRole('button', { name: button, exact: true }).click();
  };

  await page.goto('/account');
  await page.getByRole('button', { name: 'Ligar', exact: true }).click();
  await typeCode('Ligar');
  await expect(page.getByText('Confirmação em duas etapas ligada.')).toBeVisible();

  // Só quem muda o e-mail precisa confirmar a senha.
  await expect(page.getByLabel('Senha atual')).toBeHidden();
  await page.getByLabel('E-mail').fill('outro@batata.test');
  await expect(page.getByLabel('Senha atual')).toBeVisible();

  await signOutAndIn();
  await typeCode('Entrar');
  await expect(page.getByRole('heading', { name: 'Olá, Ana' })).toBeVisible();
});
