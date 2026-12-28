import type { BugStatus, Priority, Severity } from '../lib/domain/index.ts';
import type { AccountInput, DocDraft } from '../lib/service/index.ts';

// people são as contas da demonstração. A primeira é o Root.
export const people = [
  { name: 'Alex Prado', email: 'alex@lojabatata.test', profile: '' },
  { name: 'Bia Martins', email: 'bia@lojabatata.test', profile: 'QA' },
  { name: 'Davi Rocha', email: 'davi@lojabatata.test', profile: 'QA' },
  { name: 'Caio Nunes', email: 'caio@lojabatata.test', profile: 'Dev' },
  { name: 'Duda Lopes', email: 'duda@lojabatata.test', profile: 'PO' },
  { name: 'Edu Ramos', email: 'edu@lojabatata.test', profile: 'Gestor' },
];

export const accounts: AccountInput[] = [
  { name: 'Cliente novo', login: 'novo@cliente.test', password: 'Batata#123', environment: 'Homologação', notes: 'Nunca comprou. Endereço em São Paulo.' },
  { name: 'Cliente com pedidos', login: 'fiel@cliente.test', password: 'Batata#123', environment: 'Homologação', notes: 'Três pedidos entregues e um a caminho.' },
  { name: 'Atendimento', login: 'atendimento@lojabatata.test', password: 'Batata#456', environment: 'Homologação', notes: 'Entra no painel de pedidos.' },
];

export interface DemoCase {
  suite: string;
  title: string;
  tags: string;
  priority: Priority;
  pre?: string;
  data?: string;
  accounts?: string;
  // steps alterna a ação e o resultado esperado.
  steps: string[];
  automated?: boolean;
  draft?: boolean;
}

export const cases: DemoCase[] = [
  { suite: 'Checkout / Carrinho', title: 'Pedir a entrada na conta antes do pagamento', tags: 'checkout:rn-01, smoke', priority: 'high', accounts: 'Cliente com pedidos', steps: [
    'Sem entrar na conta, colocar um produto no carrinho e clicar em Pagar', 'Abre a tela de entrada',
    'Entrar como Cliente com pedidos', 'Volta para o pagamento com o mesmo carrinho',
  ] },
  { suite: 'Checkout / Carrinho', title: 'Guardar os itens do carrinho por 7 dias', tags: 'checkout:rn-03', priority: 'medium', accounts: 'Cliente novo', steps: [
    'Colocar dois produtos no carrinho e fechar o navegador', '',
    'Abrir a loja de novo no dia seguinte', 'Os dois produtos continuam no carrinho',
  ] },
  { suite: 'Checkout / Cupom', title: 'Aplicar um cupom válido no carrinho', tags: 'checkout, cupom, smoke', priority: 'high', accounts: 'Cliente novo',
    pre: 'Carrinho com um produto de R$ 100,00.', data: 'Cupom BEMVINDO10, 10% de desconto', steps: [
      'Digitar o cupom BEMVINDO10 e clicar em Aplicar', 'O resumo mostra o desconto de R$ 10,00',
      'Concluir a compra com Pix', 'O pedido é criado com o total de R$ 90,00',
    ] },
  { suite: 'Checkout / Cupom', title: 'Recusar um segundo cupom no mesmo pedido', tags: 'checkout, cupom:rn-01', priority: 'medium',
    pre: 'Carrinho com o cupom BEMVINDO10 aplicado.', data: 'Cupom FRETE5', steps: [
      'Digitar o cupom FRETE5 e clicar em Aplicar', 'Aparece o aviso "Só um cupom por pedido" e o primeiro continua valendo',
    ] },
  { suite: 'Checkout / Cupom', title: 'Recusar cupom vencido', tags: 'checkout, cupom:rn-02', priority: 'high',
    pre: 'Carrinho com um produto.', data: 'Cupom VERAO23, vencido em 31/12/2023', steps: [
      'Digitar o cupom VERAO23 e clicar em Aplicar', 'Aparece o aviso "Cupom vencido"',
      'Conferir o resumo da compra', 'O total é o preço cheio',
    ] },
  { suite: 'Checkout / Cupom', title: 'Calcular o desconto só sobre os produtos', tags: 'checkout, cupom:rn-03', priority: 'high',
    data: 'Produto de R$ 100,00, frete de R$ 20,00 e cupom BEMVINDO10', steps: [
      'Aplicar o cupom BEMVINDO10', 'O desconto é de R$ 10,00, e não de R$ 12,00',
      'Conferir o frete', 'O frete continua R$ 20,00',
    ] },
  { suite: 'Checkout / Cupom', title: 'Aceitar o cupom de primeira compra só de quem nunca comprou', tags: 'checkout, cupom:rn-04', priority: 'high',
    accounts: 'Cliente novo, Cliente com pedidos', data: 'Cupom PRIMEIRA', steps: [
      'Entrar como Cliente novo e aplicar o cupom PRIMEIRA', 'O desconto aparece no resumo',
      'Entrar como Cliente com pedidos e aplicar o mesmo cupom', 'Aparece o aviso "Cupom válido só na primeira compra"',
    ] },
  { suite: 'Checkout / Frete', title: 'Dar frete grátis acima de R$ 200', tags: 'checkout, frete:rn-01, smoke', priority: 'critical', data: 'CEP 01001-000', steps: [
    'Colocar R$ 210,00 em produtos no carrinho e informar o CEP', 'A entrega padrão aparece como grátis',
    'Tirar um produto e deixar R$ 190,00 no carrinho', 'O frete volta a ser cobrado',
  ] },
  { suite: 'Checkout / Frete', title: 'Cobrar o frete quando o cupom deixa o pedido abaixo de R$ 200', tags: 'checkout, frete:rn-01, cupom', priority: 'high',
    data: 'R$ 210,00 em produtos e cupom BEMVINDO10', steps: [
      'Informar o CEP com o carrinho em R$ 210,00', 'A entrega padrão aparece como grátis',
      'Aplicar o cupom BEMVINDO10', 'O pedido fica em R$ 189,00 e o frete é cobrado',
    ] },
  { suite: 'Checkout / Frete', title: 'Oferecer retirada quando o CEP não tem entrega', tags: 'checkout, frete:rn-02', priority: 'medium', data: 'CEP 69900-000', steps: [
    'Informar o CEP sem entrega', 'Aparece a lista de lojas para retirada',
    'Escolher uma loja', 'O frete fica zerado e o endereço da loja aparece no resumo',
  ] },
  { suite: 'Checkout / Pagamento', title: 'Pagar com Pix', tags: 'checkout, pagamento, smoke', priority: 'critical', accounts: 'Cliente com pedidos', steps: [
    'Escolher Pix e confirmar', 'Aparecem o QR Code e o código para copiar',
    'Pagar pelo banco de testes', 'O pedido passa a Pago em até um minuto',
  ] },
  { suite: 'Checkout / Pagamento', title: 'Vencer o Pix depois de 30 minutos', tags: 'checkout, pagamento:rn-01', priority: 'high', steps: [
    'Gerar o Pix e esperar 30 minutos', 'A tela avisa que o código venceu',
    'Tentar pagar o código antigo', 'O banco de testes recusa o pagamento',
  ] },
  { suite: 'Checkout / Pagamento', title: 'Parcelar no cartão com parcela mínima de R$ 20', tags: 'checkout, pagamento:rn-02', priority: 'high', data: 'Cartão de teste 4111 1111 1111 1111', steps: [
    'Abrir as parcelas de um pedido de R$ 100,00', 'São oferecidas até 5 parcelas de R$ 20,00',
    'Abrir as parcelas de um pedido de R$ 60,00', 'São oferecidas até 3 parcelas',
  ] },
  { suite: 'Checkout / Pagamento', title: 'Bloquear o cartão depois de três recusas', tags: 'checkout, pagamento:rn-03', priority: 'high', data: 'Cartão de teste 4000 0000 0000 0002, sempre recusado', steps: [
    'Tentar pagar três vezes com o cartão recusado', 'Cada tentativa mostra "Pagamento recusado"',
    'Tentar pela quarta vez', 'Aparece "Cartão bloqueado por uma hora"',
  ] },
  { suite: 'Catálogo / Busca', title: 'Buscar sem acento e achar com acento', tags: 'catálogo, busca:rn-01', priority: 'medium', automated: true, steps: [
    'Buscar por "feijao"', 'Aparecem os produtos com "Feijão" no nome',
  ] },
  { suite: 'Catálogo / Busca', title: 'Mostrar produto sem estoque no fim da lista', tags: 'catálogo, busca:rn-02', priority: 'low', steps: [
    'Buscar por um produto com um item sem estoque', 'O item sem estoque é o último, com o aviso "Esgotado"',
  ] },
  { suite: 'Catálogo / Busca', title: 'Filtrar por preço e marca ao mesmo tempo', tags: 'catálogo, busca', priority: 'medium', automated: true, steps: [
    'Filtrar de R$ 50 a R$ 100 e por uma marca', 'Só aparecem produtos da marca dentro da faixa',
    'Limpar os filtros', 'A lista volta inteira',
  ] },
  { suite: 'Catálogo / Produto', title: 'Trocar a cor muda a foto e o preço', tags: 'catálogo, produto', priority: 'medium', steps: [
    'Abrir um produto com duas cores e trocar a cor', 'A foto e o preço são os da cor escolhida',
  ] },
  { suite: 'Catálogo / Produto', title: 'Avisar quando o produto volta ao estoque', tags: 'catálogo, produto', priority: 'low', steps: [
    'Pedir o aviso em um produto esgotado', 'Aparece "Você será avisado por e-mail"',
    'Repor o estoque pelo painel', 'Chega um e-mail só, com o link do produto',
  ] },
  { suite: 'Conta / Entrada', title: 'Entrar com e-mail e senha', tags: 'conta, login, smoke', priority: 'critical', automated: true, accounts: 'Cliente novo', steps: [
    'Informar o e-mail e a senha', 'Abre a página inicial com o nome da pessoa',
  ] },
  { suite: 'Conta / Entrada', title: 'Bloquear a conta depois de cinco tentativas erradas', tags: 'conta, login:rn-01', priority: 'high', accounts: 'Cliente novo', steps: [
    'Errar a senha cinco vezes', 'Aparece "Conta bloqueada por 15 minutos"',
    'Entrar com a senha certa', 'A entrada continua bloqueada',
    'Esperar 15 minutos e entrar', 'A entrada funciona',
  ] },
  { suite: 'Conta / Entrada', title: 'Criar uma senha nova pelo link do e-mail', tags: 'conta, login:rn-02', priority: 'high', steps: [
    'Pedir uma senha nova e abrir o link do e-mail', 'Abre a tela de senha nova',
    'Usar o mesmo link depois de uma hora', 'Aparece "Este link venceu"',
  ] },
  { suite: 'Conta / Entrada', title: 'Continuar conectado por 30 dias', tags: 'conta, login:rn-03', priority: 'low', steps: [
    'Entrar com "Continuar conectado" marcado e fechar o navegador', '',
    'Abrir a loja no dia seguinte', 'A conta continua aberta',
  ] },
  { suite: 'Conta / Cadastro', title: 'Recusar cadastro com e-mail já usado', tags: 'conta, cadastro', priority: 'high', steps: [
    'Criar uma conta com o e-mail de Cliente com pedidos', 'Aparece "Este e-mail já tem conta", com o link para entrar',
  ] },
  { suite: 'Conta / Cadastro', title: 'Completar o endereço pelo CEP', tags: 'conta, cadastro', priority: 'medium', automated: true, data: 'CEP 01001-000', steps: [
    'Informar o CEP', 'Rua, bairro e cidade aparecem preenchidos',
  ] },
  { suite: 'Pedidos / Acompanhamento', title: 'Acompanhar a entrega pelo código de rastreio', tags: 'pedidos', priority: 'medium', accounts: 'Cliente com pedidos', steps: [
    'Abrir o pedido que está a caminho', 'Aparecem as etapas da entrega, com data e hora',
  ] },
  { suite: 'Pedidos / Acompanhamento', title: 'Cancelar o pedido antes do envio', tags: 'pedidos, smoke', priority: 'high', accounts: 'Cliente com pedidos', steps: [
    'Cancelar um pedido pago que ainda não saiu', 'O pedido passa a Cancelado e o valor é devolvido',
  ] },
  { suite: 'Pedidos / Troca e devolução', title: 'Pedir a troca até 30 dias depois da entrega', tags: 'pedidos, devolução:rn-01', priority: 'high', accounts: 'Cliente com pedidos', steps: [
    'Abrir um pedido entregue há 30 dias', 'O botão Trocar aparece',
    'Abrir um pedido entregue há 31 dias', 'O botão não aparece, e o texto explica o prazo',
  ] },
  { suite: 'Pedidos / Troca e devolução', title: 'Devolver o valor no mesmo meio de pagamento', tags: 'pedidos, devolução:rn-02', priority: 'critical', accounts: 'Cliente com pedidos, Atendimento', steps: [
    'Devolver um produto pago com Pix', 'O valor volta por Pix em até dois dias úteis',
    'Devolver um produto pago no cartão', 'O estorno aparece na fatura do cartão',
  ] },
  { suite: 'Checkout / Pagamento', title: 'Devolver o estoque quando o pagamento não termina', tags: 'checkout:rn-02, pagamento', priority: 'high', draft: true, data: 'Produto com uma unidade em estoque', steps: [
    'Começar o pagamento com a última unidade e fechar a página', 'O produto aparece como esgotado para os outros',
    'Esperar 30 minutos', 'A unidade volta ao estoque',
  ] },
  { suite: 'Pedidos / Troca e devolução', title: 'Trocar por outro tamanho sem pagar frete', tags: 'pedidos, devolução', priority: 'medium', draft: true, accounts: 'Cliente com pedidos', steps: [
    'Pedir a troca por outro tamanho', 'A etiqueta de envio é gratuita',
    'Conferir o pedido novo', 'O total é R$ 0,00',
  ] },
];

export const appCases: DemoCase[] = [
  { suite: 'Entrada', title: 'Entrar com a digital', tags: 'login', priority: 'high', steps: ['Ligar a entrada por digital e abrir o aplicativo', 'A conta abre sem pedir senha'] },
  { suite: 'Entrada', title: 'Continuar de onde parou no site', tags: 'login, checkout', priority: 'medium', steps: ['Encher o carrinho no site e abrir o aplicativo', 'O carrinho é o mesmo'] },
  { suite: 'Notificações', title: 'Avisar quando o pedido sai para entrega', tags: 'pedidos', priority: 'medium', steps: ['Enviar um pedido pelo painel', 'A notificação chega e abre o pedido'] },
  { suite: 'Notificações', title: 'Respeitar quem desligou as notificações', tags: 'conta', priority: 'high', steps: ['Desligar as notificações e enviar um pedido', 'Nenhuma notificação chega'] },
  { suite: 'Compra', title: 'Pagar com a carteira do celular', tags: 'checkout, pagamento', priority: 'critical', steps: ['Escolher a carteira e confirmar com a digital', 'O pedido é criado como Pago'] },
];

// Release é uma versão da loja que passou pelo regressivo.
export interface Release {
  build: string;
  daysAgo: number;
  // failures é a chance, em porcentagem, de um caso falhar.
  failures: number;
  failing: string[];
}

export const releases: Release[] = [
  { build: '1.0.0', daysAgo: 158, failures: 18, failing: ['Recusar cupom vencido', 'Buscar sem acento e achar com acento'] },
  { build: '1.1.0', daysAgo: 128, failures: 13, failing: ['Parcelar no cartão com parcela mínima de R$ 20'] },
  { build: '1.2.0', daysAgo: 98, failures: 10, failing: ['Vencer o Pix depois de 30 minutos', 'Filtrar por preço e marca ao mesmo tempo'] },
  { build: '1.3.0', daysAgo: 68, failures: 6, failing: ['Aceitar o cupom de primeira compra só de quem nunca comprou'] },
  { build: '1.4.0', daysAgo: 37, failures: 3, failing: ['Devolver o valor no mesmo meio de pagamento'] },
  { build: '1.5.0', daysAgo: 2, failures: 0, failing: ['Dar frete grátis acima de R$ 200', 'Bloquear o cartão depois de três recusas'] },
];

interface Move {
  daysAgo: number;
  status: BugStatus;
  fixed?: string;
  note?: string;
}

interface DemoBug {
  daysAgo: number;
  title: string;
  tags: string;
  severity: Severity;
  found: string;
  testCase?: string;
  reporter: string;
  assignee: string;
  description?: string;
  steps?: string;
  got?: string;
  want?: string;
  evidence?: boolean;
  moves?: Move[];
}

// fixedAndClosed é a história mais comum: alguém corrige e outra pessoa confere.
const fixedAndClosed = (started: number, solved: number, retested: number, version: string): Move[] => [
  { daysAgo: started, status: 'in_progress' },
  { daysAgo: solved, status: 'resolved', fixed: version },
  { daysAgo: retested, status: 'closed', note: `Retestado na ${version}: corrigido.` },
];

export const bugs: DemoBug[] = [
  { daysAgo: 158, title: 'Cupom vencido ainda dá desconto', tags: 'checkout, cupom:rn-02', severity: 'high', found: '1.0.0', testCase: 'Recusar cupom vencido',
    reporter: 'Bia Martins', assignee: 'Caio Nunes', steps: '1. Colocar um produto no carrinho\n2. Aplicar o cupom VERAO23', got: '20% de desconto aplicado', want: 'Aviso "Cupom vencido" e o preço cheio',
    moves: fixedAndClosed(156, 152, 150, '1.0.1') },
  { daysAgo: 158, title: 'Busca sem acento não traz resultados', tags: 'catálogo, busca:rn-01', severity: 'medium', found: '1.0.0', testCase: 'Buscar sem acento e achar com acento',
    reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: fixedAndClosed(150, 140, 128, '1.1.0') },
  { daysAgo: 157, title: 'Botão de pagar some em tela pequena', tags: 'checkout, pagamento', severity: 'critical', found: '1.0.0', reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: fixedAndClosed(157, 156, 155, '1.0.1') },
  { daysAgo: 155, title: 'Frete grátis não aparece com o endereço salvo', tags: 'checkout, frete', severity: 'medium', found: '1.0.0', reporter: 'Bia Martins', assignee: 'Caio Nunes', moves: fixedAndClosed(148, 141, 127, '1.1.0') },
  { daysAgo: 154, title: 'E-mail de confirmação chega sem o número do pedido', tags: 'pedidos', severity: 'low', found: '1.0.0', reporter: 'Duda Lopes', assignee: 'Caio Nunes', moves: fixedAndClosed(145, 138, 126, '1.1.0') },
  { daysAgo: 128, title: 'As parcelas somam mais que o total', tags: 'checkout, pagamento:rn-02', severity: 'critical', found: '1.1.0', testCase: 'Parcelar no cartão com parcela mínima de R$ 20',
    reporter: 'Bia Martins', assignee: 'Caio Nunes', moves: fixedAndClosed(128, 126, 125, '1.1.1') },
  { daysAgo: 127, title: 'Total errado depois de tirar o cupom', tags: 'checkout, cupom', severity: 'high', found: '1.1.0', reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: [
    { daysAgo: 125, status: 'in_progress' }, { daysAgo: 122, status: 'resolved', fixed: '1.1.1' }, { daysAgo: 121, status: 'open', note: 'Ainda acontece com dois produtos no carrinho.' },
    { daysAgo: 118, status: 'resolved', fixed: '1.1.2' }, { daysAgo: 117, status: 'closed', note: 'Retestado na 1.1.2: corrigido.' },
  ] },
  { daysAgo: 126, title: 'E-mail de senha nova demora dez minutos', tags: 'conta, login', severity: 'medium', found: '1.1.0', reporter: 'Duda Lopes', assignee: 'Caio Nunes', moves: fixedAndClosed(119, 110, 97, '1.2.0') },
  { daysAgo: 98, title: 'Pix vencido continua aceitando pagamento', tags: 'checkout, pagamento:rn-01', severity: 'critical', found: '1.2.0', testCase: 'Vencer o Pix depois de 30 minutos',
    reporter: 'Bia Martins', assignee: 'Caio Nunes', moves: fixedAndClosed(98, 95, 94, '1.2.1') },
  { daysAgo: 97, title: 'O filtro ignora o preço máximo', tags: 'catálogo, busca', severity: 'medium', found: '1.2.0', testCase: 'Filtrar por preço e marca ao mesmo tempo',
    reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: fixedAndClosed(90, 82, 68, '1.3.0') },
  { daysAgo: 92, title: 'O cadastro aceita um CEP que não existe', tags: 'conta, cadastro', severity: 'medium', found: '1.2.0', reporter: 'Davi Rocha', assignee: 'Duda Lopes', moves: [
    { daysAgo: 89, status: 'not_a_bug', note: 'O serviço de CEP estava fora do ar. A loja aceita e confere depois, como combinado.' },
  ] },
  { daysAgo: 68, title: 'Cupom de primeira compra aceito em conta antiga', tags: 'checkout, cupom:rn-04', severity: 'high', found: '1.3.0', testCase: 'Aceitar o cupom de primeira compra só de quem nunca comprou',
    reporter: 'Bia Martins', assignee: 'Caio Nunes', moves: fixedAndClosed(66, 61, 60, '1.3.1') },
  { daysAgo: 67, title: 'Rastreio mostra a data no formato errado', tags: 'pedidos', severity: 'low', found: '1.3.0', reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: fixedAndClosed(58, 50, 37, '1.4.0') },
  { daysAgo: 65, title: 'As tentativas de senha não zeram depois de entrar', tags: 'conta, login:rn-01', severity: 'high', found: '1.3.0', reporter: 'Bia Martins', assignee: 'Caio Nunes', moves: fixedAndClosed(60, 52, 36, '1.4.0') },
  { daysAgo: 37, title: 'Devolução de Pix volta como crédito na loja', tags: 'pedidos, devolução:rn-02', severity: 'critical', found: '1.4.0', testCase: 'Devolver o valor no mesmo meio de pagamento',
    reporter: 'Bia Martins', assignee: 'Caio Nunes', moves: fixedAndClosed(36, 33, 32, '1.4.1') },
  { daysAgo: 34, title: 'Parcelamento em 10 vezes não aparece no celular', tags: 'checkout, pagamento:rn-02', severity: 'high', found: '1.4.0', reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: fixedAndClosed(31, 28, 26, '1.4.1') },
  { daysAgo: 29, title: 'Aviso de volta ao estoque chega duas vezes', tags: 'catálogo, produto', severity: 'low', found: '1.4.1', reporter: 'Duda Lopes', assignee: 'Caio Nunes' },
  { daysAgo: 2, title: 'Frete cobrado em pedido acima de R$ 200', tags: 'checkout, frete:rn-01', severity: 'critical', found: '1.5.0', testCase: 'Dar frete grátis acima de R$ 200',
    reporter: 'Bia Martins', assignee: 'Caio Nunes', evidence: true,
    description: 'Só acontece quando o CEP é informado antes do segundo produto.',
    steps: '1. Colocar um produto de R$ 150,00 no carrinho\n2. Informar o CEP 01001-000\n3. Colocar um produto de R$ 60,00',
    got: 'Frete de R$ 18,90 em um pedido de R$ 210,00', want: 'Frete grátis, pela RN-01 de Checkout / Frete',
    moves: [{ daysAgo: 1, status: 'in_progress', note: 'O frete não é recalculado quando o carrinho muda.' }] },
  { daysAgo: 2, title: 'Cartão bloqueado libera antes de uma hora', tags: 'checkout, pagamento:rn-03', severity: 'high', found: '1.5.0', testCase: 'Bloquear o cartão depois de três recusas',
    reporter: 'Davi Rocha', assignee: 'Caio Nunes', got: 'O cartão volta a ser aceito depois de 10 minutos', want: 'Bloqueio de uma hora' },
  { daysAgo: 1, title: 'O carrinho esvazia ao trocar de aba', tags: 'checkout', severity: 'medium', found: '1.5.0', reporter: 'Davi Rocha', assignee: 'Caio Nunes', moves: [
    { daysAgo: 0, status: 'resolved', fixed: '1.5.1', note: 'Pronto para reteste.' },
  ] },
];

interface DemoPage {
  parent?: string;
  title: string;
  tags: string;
  author: string;
  daysAgo: number;
  body?: string;
  // change e changed registram uma mudança no sistema, feita depois.
  change?: string;
  changed?: string;
}

const paymentRules = (installments: number) => `Pix, cartão e boleto. O pedido só é criado depois que o pagamento é aprovado; no boleto, ele fica aguardando.

## Regras de negócio

- **RN-01** O Pix vence em 30 minutos.
- **RN-02** O cartão aceita até ${installments} parcelas, com mínimo de R$ 20 em cada uma.
- **RN-03** Depois de três recusas seguidas, o cartão fica bloqueado por uma hora.
- **RN-04** O boleto só aparece para compras acima de R$ 30.

## Situações do pagamento

| Situação | O que significa |
| --- | --- |
| Aguardando | O cliente ainda não pagou |
| Pago | O valor foi confirmado |
| Recusado | O banco não aprovou |
| Devolvido | O valor voltou para o cliente |
`;

export const pages: DemoPage[] = [
  { title: 'Checkout', tags: 'checkout', author: 'Duda Lopes', daysAgo: 160, body: `O checkout leva do carrinho ao pedido pago, em três etapas: entrega, pagamento e revisão.

## Quem usa

Todo cliente com um produto no carrinho. O Atendimento vê o carrinho pelo painel, mas não compra por ninguém.

## Regras de negócio

- **RN-01** O cliente precisa entrar na conta antes de pagar.
- **RN-02** O estoque é reservado por 30 minutos quando o pagamento começa.
- **RN-03** O carrinho guarda os itens por 7 dias.

## Do que depende

Estoque, cálculo de frete e o serviço de pagamento.
` },
  { parent: 'Checkout', title: 'Cupom de desconto', tags: 'checkout, cupom', author: 'Duda Lopes', daysAgo: 160, body: `O cliente digita um código no carrinho e paga menos. O marketing cria os cupons no painel, com validade e limite de uso.

## Regras de negócio

- **RN-01** Cada pedido aceita um cupom.
- **RN-02** O cupom vencido é recusado com o aviso "Cupom vencido".
- **RN-03** O desconto vale sobre os produtos, e não sobre o frete.
- **RN-04** O cupom de primeira compra só vale para quem nunca comprou.
- **RN-05** O desconto nunca passa do valor dos produtos.

## Exemplo

Um pedido de R$ 100,00, com frete de R$ 20,00 e o cupom BEMVINDO10, fica assim:

| Item | Valor |
| --- | --- |
| Produtos | R$ 100,00 |
| Desconto | − R$ 10,00 |
| Frete | R$ 20,00 |
| **Total** | **R$ 110,00** |

> O frete grátis olha o valor **depois** do desconto. Veja a página de frete.
` },
  { parent: 'Checkout', title: 'Frete', tags: 'checkout, frete', author: 'Duda Lopes', daysAgo: 158, body: `O frete aparece assim que o cliente informa o CEP, e muda quando o carrinho muda.

## Regras de negócio

- **RN-01** O frete é grátis acima de R$ 200 em produtos, depois do desconto.
- **RN-02** Quando o CEP não tem entrega, o cliente escolhe uma loja para retirar.
- **RN-03** O prazo conta em dias úteis, a partir do pagamento.
` },
  { parent: 'Checkout', title: 'Pagamento', tags: 'checkout, pagamento', author: 'Caio Nunes', daysAgo: 157, body: paymentRules(6),
    change: 'O parcelamento passou de 6 para 10 vezes.', changed: paymentRules(10) },
  { title: 'Catálogo', tags: 'catálogo', author: 'Duda Lopes', daysAgo: 150 },
  { parent: 'Catálogo', title: 'Busca', tags: 'busca, catálogo', author: 'Caio Nunes', daysAgo: 150, body: `A busca procura no nome, na marca e na descrição do produto.

## Regras de negócio

- **RN-01** A busca ignora acentos e maiúsculas.
- **RN-02** O produto sem estoque aparece no fim da lista.
- **RN-03** A busca sem resultado sugere até quatro produtos parecidos.
` },
  { title: 'Conta', tags: 'conta', author: 'Duda Lopes', daysAgo: 200 },
  { parent: 'Conta', title: 'Entrada', tags: 'conta, login', author: 'Caio Nunes', daysAgo: 200, body: `O cliente entra com e-mail e senha. Quem esquece a senha recebe um link por e-mail.

## Regras de negócio

- **RN-01** Cinco tentativas erradas bloqueiam a conta por 15 minutos.
- **RN-02** O link de senha nova vale por uma hora.
- **RN-03** Com "Continuar conectado" marcado, a conta fica aberta por 30 dias.
` },
  { title: 'Pedidos', tags: 'pedidos', author: 'Duda Lopes', daysAgo: 120 },
  { parent: 'Pedidos', title: 'Troca e devolução', tags: 'devolução, pedidos', author: 'Duda Lopes', daysAgo: 120, body: `O cliente pede a troca ou a devolução pela página do pedido. O Atendimento aprova no painel.

## Regras de negócio

- **RN-01** A troca pode ser pedida até 30 dias depois da entrega.
- **RN-02** O valor volta pelo mesmo meio de pagamento.
- **RN-03** Produto com defeito não paga frete de volta.
` },
];

export const proposal: DocDraft = {
  path: 'Checkout / Frete',
  note: 'A retirada na loja ganhou prazo, segundo o código da entrega.',
  body: `O frete aparece assim que o cliente informa o CEP, e muda quando o carrinho muda.

## Regras de negócio

- **RN-01** O frete é grátis acima de R$ 200 em produtos, depois do desconto.
- **RN-02** Quando o CEP não tem entrega, o cliente escolhe uma loja para retirar.
- **RN-03** O prazo conta em dias úteis, a partir do pagamento.
- **RN-04** O produto fica guardado na loja por 10 dias.

## Dúvidas em aberto

- [ ] O que acontece com o pedido que ninguém retira?
`,
};
