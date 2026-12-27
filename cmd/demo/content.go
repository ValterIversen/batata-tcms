package main

import (
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// people são as contas da demonstração. A primeira é o Root.
var people = []struct {
	name, email string
	role        domain.Role
}{
	{"Alex Prado", "alex@lojabatata.test", ""},
	{"Bia Martins", "bia@lojabatata.test", domain.RoleMember},
	{"Davi Rocha", "davi@lojabatata.test", domain.RoleMember},
	{"Caio Nunes", "caio@lojabatata.test", domain.RoleMember},
	{"Duda Lopes", "duda@lojabatata.test", domain.RoleMember},
	{"Edu Ramos", "edu@lojabatata.test", domain.RoleAdmin},
}

var accounts = []service.AccountInput{
	{Name: "Cliente novo", Login: "novo@cliente.test", Password: "Batata#123", Environment: "Homologação", Notes: "Nunca comprou. Endereço em São Paulo."},
	{Name: "Cliente com pedidos", Login: "fiel@cliente.test", Password: "Batata#123", Environment: "Homologação", Notes: "Três pedidos entregues e um a caminho."},
	{Name: "Atendimento", Login: "atendimento@lojabatata.test", Password: "Batata#456", Environment: "Homologação", Notes: "Entra no painel de pedidos."},
}

type demoCase struct {
	suite, title, tags string
	priority           domain.Priority
	pre, data          string
	accounts           string
	// steps alterna a ação e o resultado esperado.
	steps     []string
	automated bool
	draft     bool
}

func (c demoCase) toDraft() service.CaseDraft {
	draft := service.CaseDraft{Suite: c.suite, CaseInput: service.CaseInput{
		Title: c.title, Tags: c.tags, Priority: c.priority, Preconditions: c.pre, TestData: c.data, Automated: c.automated,
	}}
	if c.accounts != "" {
		draft.Accounts = strings.Split(c.accounts, ", ")
	}
	for i := 0; i+1 < len(c.steps); i += 2 {
		draft.Steps = append(draft.Steps, domain.Step{Position: i / 2, Action: c.steps[i], Expected: c.steps[i+1]})
	}
	return draft
}

var cases = []demoCase{
	{suite: "Checkout / Carrinho", title: "Pedir a entrada na conta antes do pagamento", tags: "checkout:rn-01, smoke", priority: domain.PriorityHigh, accounts: "Cliente com pedidos", steps: []string{
		"Sem entrar na conta, colocar um produto no carrinho e clicar em Pagar", "Abre a tela de entrada",
		"Entrar como Cliente com pedidos", "Volta para o pagamento com o mesmo carrinho",
	}},
	{suite: "Checkout / Carrinho", title: "Guardar os itens do carrinho por 7 dias", tags: "checkout:rn-03", priority: domain.PriorityMedium, accounts: "Cliente novo", steps: []string{
		"Colocar dois produtos no carrinho e fechar o navegador", "",
		"Abrir a loja de novo no dia seguinte", "Os dois produtos continuam no carrinho",
	}},
	{suite: "Checkout / Cupom", title: "Aplicar um cupom válido no carrinho", tags: "checkout, cupom, smoke", priority: domain.PriorityHigh, accounts: "Cliente novo",
		pre: "Carrinho com um produto de R$ 100,00.", data: "Cupom BEMVINDO10, 10% de desconto", steps: []string{
			"Digitar o cupom BEMVINDO10 e clicar em Aplicar", "O resumo mostra o desconto de R$ 10,00",
			"Concluir a compra com Pix", "O pedido é criado com o total de R$ 90,00",
		}},
	{suite: "Checkout / Cupom", title: "Recusar um segundo cupom no mesmo pedido", tags: "checkout, cupom:rn-01", priority: domain.PriorityMedium,
		pre: "Carrinho com o cupom BEMVINDO10 aplicado.", data: "Cupom FRETE5", steps: []string{
			"Digitar o cupom FRETE5 e clicar em Aplicar", "Aparece o aviso \"Só um cupom por pedido\" e o primeiro continua valendo",
		}},
	{suite: "Checkout / Cupom", title: "Recusar cupom vencido", tags: "checkout, cupom:rn-02", priority: domain.PriorityHigh,
		pre: "Carrinho com um produto.", data: "Cupom VERAO23, vencido em 31/12/2023", steps: []string{
			"Digitar o cupom VERAO23 e clicar em Aplicar", "Aparece o aviso \"Cupom vencido\"",
			"Conferir o resumo da compra", "O total é o preço cheio",
		}},
	{suite: "Checkout / Cupom", title: "Calcular o desconto só sobre os produtos", tags: "checkout, cupom:rn-03", priority: domain.PriorityHigh,
		data: "Produto de R$ 100,00, frete de R$ 20,00 e cupom BEMVINDO10", steps: []string{
			"Aplicar o cupom BEMVINDO10", "O desconto é de R$ 10,00, e não de R$ 12,00",
			"Conferir o frete", "O frete continua R$ 20,00",
		}},
	{suite: "Checkout / Cupom", title: "Aceitar o cupom de primeira compra só de quem nunca comprou", tags: "checkout, cupom:rn-04", priority: domain.PriorityHigh,
		accounts: "Cliente novo, Cliente com pedidos", data: "Cupom PRIMEIRA", steps: []string{
			"Entrar como Cliente novo e aplicar o cupom PRIMEIRA", "O desconto aparece no resumo",
			"Entrar como Cliente com pedidos e aplicar o mesmo cupom", "Aparece o aviso \"Cupom válido só na primeira compra\"",
		}},
	{suite: "Checkout / Frete", title: "Dar frete grátis acima de R$ 200", tags: "checkout, frete:rn-01, smoke", priority: domain.PriorityCritical, data: "CEP 01001-000", steps: []string{
		"Colocar R$ 210,00 em produtos no carrinho e informar o CEP", "A entrega padrão aparece como grátis",
		"Tirar um produto e deixar R$ 190,00 no carrinho", "O frete volta a ser cobrado",
	}},
	{suite: "Checkout / Frete", title: "Cobrar o frete quando o cupom deixa o pedido abaixo de R$ 200", tags: "checkout, frete:rn-01, cupom", priority: domain.PriorityHigh,
		data: "R$ 210,00 em produtos e cupom BEMVINDO10", steps: []string{
			"Informar o CEP com o carrinho em R$ 210,00", "A entrega padrão aparece como grátis",
			"Aplicar o cupom BEMVINDO10", "O pedido fica em R$ 189,00 e o frete é cobrado",
		}},
	{suite: "Checkout / Frete", title: "Oferecer retirada quando o CEP não tem entrega", tags: "checkout, frete:rn-02", priority: domain.PriorityMedium, data: "CEP 69900-000", steps: []string{
		"Informar o CEP sem entrega", "Aparece a lista de lojas para retirada",
		"Escolher uma loja", "O frete fica zerado e o endereço da loja aparece no resumo",
	}},
	{suite: "Checkout / Pagamento", title: "Pagar com Pix", tags: "checkout, pagamento, smoke", priority: domain.PriorityCritical, accounts: "Cliente com pedidos", steps: []string{
		"Escolher Pix e confirmar", "Aparecem o QR Code e o código para copiar",
		"Pagar pelo banco de testes", "O pedido passa a Pago em até um minuto",
	}},
	{suite: "Checkout / Pagamento", title: "Vencer o Pix depois de 30 minutos", tags: "checkout, pagamento:rn-01", priority: domain.PriorityHigh, steps: []string{
		"Gerar o Pix e esperar 30 minutos", "A tela avisa que o código venceu",
		"Tentar pagar o código antigo", "O banco de testes recusa o pagamento",
	}},
	{suite: "Checkout / Pagamento", title: "Parcelar no cartão com parcela mínima de R$ 20", tags: "checkout, pagamento:rn-02", priority: domain.PriorityHigh, data: "Cartão de teste 4111 1111 1111 1111", steps: []string{
		"Abrir as parcelas de um pedido de R$ 100,00", "São oferecidas até 5 parcelas de R$ 20,00",
		"Abrir as parcelas de um pedido de R$ 60,00", "São oferecidas até 3 parcelas",
	}},
	{suite: "Checkout / Pagamento", title: "Bloquear o cartão depois de três recusas", tags: "checkout, pagamento:rn-03", priority: domain.PriorityHigh, data: "Cartão de teste 4000 0000 0000 0002, sempre recusado", steps: []string{
		"Tentar pagar três vezes com o cartão recusado", "Cada tentativa mostra \"Pagamento recusado\"",
		"Tentar pela quarta vez", "Aparece \"Cartão bloqueado por uma hora\"",
	}},
	{suite: "Catálogo / Busca", title: "Buscar sem acento e achar com acento", tags: "catálogo, busca:rn-01", priority: domain.PriorityMedium, automated: true, steps: []string{
		"Buscar por \"feijao\"", "Aparecem os produtos com \"Feijão\" no nome",
	}},
	{suite: "Catálogo / Busca", title: "Mostrar produto sem estoque no fim da lista", tags: "catálogo, busca:rn-02", priority: domain.PriorityLow, steps: []string{
		"Buscar por um produto com um item sem estoque", "O item sem estoque é o último, com o aviso \"Esgotado\"",
	}},
	{suite: "Catálogo / Busca", title: "Filtrar por preço e marca ao mesmo tempo", tags: "catálogo, busca", priority: domain.PriorityMedium, automated: true, steps: []string{
		"Filtrar de R$ 50 a R$ 100 e por uma marca", "Só aparecem produtos da marca dentro da faixa",
		"Limpar os filtros", "A lista volta inteira",
	}},
	{suite: "Catálogo / Produto", title: "Trocar a cor muda a foto e o preço", tags: "catálogo, produto", priority: domain.PriorityMedium, steps: []string{
		"Abrir um produto com duas cores e trocar a cor", "A foto e o preço são os da cor escolhida",
	}},
	{suite: "Catálogo / Produto", title: "Avisar quando o produto volta ao estoque", tags: "catálogo, produto", priority: domain.PriorityLow, steps: []string{
		"Pedir o aviso em um produto esgotado", "Aparece \"Você será avisado por e-mail\"",
		"Repor o estoque pelo painel", "Chega um e-mail só, com o link do produto",
	}},
	{suite: "Conta / Entrada", title: "Entrar com e-mail e senha", tags: "conta, login, smoke", priority: domain.PriorityCritical, automated: true, accounts: "Cliente novo", steps: []string{
		"Informar o e-mail e a senha", "Abre a página inicial com o nome da pessoa",
	}},
	{suite: "Conta / Entrada", title: "Bloquear a conta depois de cinco tentativas erradas", tags: "conta, login:rn-01", priority: domain.PriorityHigh, accounts: "Cliente novo", steps: []string{
		"Errar a senha cinco vezes", "Aparece \"Conta bloqueada por 15 minutos\"",
		"Entrar com a senha certa", "A entrada continua bloqueada",
		"Esperar 15 minutos e entrar", "A entrada funciona",
	}},
	{suite: "Conta / Entrada", title: "Criar uma senha nova pelo link do e-mail", tags: "conta, login:rn-02", priority: domain.PriorityHigh, steps: []string{
		"Pedir uma senha nova e abrir o link do e-mail", "Abre a tela de senha nova",
		"Usar o mesmo link depois de uma hora", "Aparece \"Este link venceu\"",
	}},
	{suite: "Conta / Entrada", title: "Continuar conectado por 30 dias", tags: "conta, login:rn-03", priority: domain.PriorityLow, steps: []string{
		"Entrar com \"Continuar conectado\" marcado e fechar o navegador", "",
		"Abrir a loja no dia seguinte", "A conta continua aberta",
	}},
	{suite: "Conta / Cadastro", title: "Recusar cadastro com e-mail já usado", tags: "conta, cadastro", priority: domain.PriorityHigh, steps: []string{
		"Criar uma conta com o e-mail de Cliente com pedidos", "Aparece \"Este e-mail já tem conta\", com o link para entrar",
	}},
	{suite: "Conta / Cadastro", title: "Completar o endereço pelo CEP", tags: "conta, cadastro", priority: domain.PriorityMedium, automated: true, data: "CEP 01001-000", steps: []string{
		"Informar o CEP", "Rua, bairro e cidade aparecem preenchidos",
	}},
	{suite: "Pedidos / Acompanhamento", title: "Acompanhar a entrega pelo código de rastreio", tags: "pedidos", priority: domain.PriorityMedium, accounts: "Cliente com pedidos", steps: []string{
		"Abrir o pedido que está a caminho", "Aparecem as etapas da entrega, com data e hora",
	}},
	{suite: "Pedidos / Acompanhamento", title: "Cancelar o pedido antes do envio", tags: "pedidos, smoke", priority: domain.PriorityHigh, accounts: "Cliente com pedidos", steps: []string{
		"Cancelar um pedido pago que ainda não saiu", "O pedido passa a Cancelado e o valor é devolvido",
	}},
	{suite: "Pedidos / Troca e devolução", title: "Pedir a troca até 30 dias depois da entrega", tags: "pedidos, devolução:rn-01", priority: domain.PriorityHigh, accounts: "Cliente com pedidos", steps: []string{
		"Abrir um pedido entregue há 30 dias", "O botão Trocar aparece",
		"Abrir um pedido entregue há 31 dias", "O botão não aparece, e o texto explica o prazo",
	}},
	{suite: "Pedidos / Troca e devolução", title: "Devolver o valor no mesmo meio de pagamento", tags: "pedidos, devolução:rn-02", priority: domain.PriorityCritical, accounts: "Cliente com pedidos, Atendimento", steps: []string{
		"Devolver um produto pago com Pix", "O valor volta por Pix em até dois dias úteis",
		"Devolver um produto pago no cartão", "O estorno aparece na fatura do cartão",
	}},
	{suite: "Checkout / Pagamento", title: "Devolver o estoque quando o pagamento não termina", tags: "checkout:rn-02, pagamento", priority: domain.PriorityHigh, draft: true, data: "Produto com uma unidade em estoque", steps: []string{
		"Começar o pagamento com a última unidade e fechar a página", "O produto aparece como esgotado para os outros",
		"Esperar 30 minutos", "A unidade volta ao estoque",
	}},
	{suite: "Pedidos / Troca e devolução", title: "Trocar por outro tamanho sem pagar frete", tags: "pedidos, devolução", priority: domain.PriorityMedium, draft: true, accounts: "Cliente com pedidos", steps: []string{
		"Pedir a troca por outro tamanho", "A etiqueta de envio é gratuita",
		"Conferir o pedido novo", "O total é R$ 0,00",
	}},
}

var appCases = []demoCase{
	{suite: "Entrada", title: "Entrar com a digital", tags: "login", priority: domain.PriorityHigh, steps: []string{"Ligar a entrada por digital e abrir o aplicativo", "A conta abre sem pedir senha"}},
	{suite: "Entrada", title: "Continuar de onde parou no site", tags: "login, checkout", priority: domain.PriorityMedium, steps: []string{"Encher o carrinho no site e abrir o aplicativo", "O carrinho é o mesmo"}},
	{suite: "Notificações", title: "Avisar quando o pedido sai para entrega", tags: "pedidos", priority: domain.PriorityMedium, steps: []string{"Enviar um pedido pelo painel", "A notificação chega e abre o pedido"}},
	{suite: "Notificações", title: "Respeitar quem desligou as notificações", tags: "conta", priority: domain.PriorityHigh, steps: []string{"Desligar as notificações e enviar um pedido", "Nenhuma notificação chega"}},
	{suite: "Compra", title: "Pagar com a carteira do celular", tags: "checkout, pagamento", priority: domain.PriorityCritical, steps: []string{"Escolher a carteira e confirmar com a digital", "O pedido é criado como Pago"}},
}

// release é uma versão da loja que passou pelo regressivo.
type release struct {
	build   string
	daysAgo int
	// failures é a chance, em porcentagem, de um caso falhar.
	failures int
	failing  []string
}

var releases = []release{
	{build: "1.0.0", daysAgo: 158, failures: 18, failing: []string{"Recusar cupom vencido", "Buscar sem acento e achar com acento"}},
	{build: "1.1.0", daysAgo: 128, failures: 13, failing: []string{"Parcelar no cartão com parcela mínima de R$ 20"}},
	{build: "1.2.0", daysAgo: 98, failures: 10, failing: []string{"Vencer o Pix depois de 30 minutos", "Filtrar por preço e marca ao mesmo tempo"}},
	{build: "1.3.0", daysAgo: 68, failures: 6, failing: []string{"Aceitar o cupom de primeira compra só de quem nunca comprou"}},
	{build: "1.4.0", daysAgo: 37, failures: 3, failing: []string{"Devolver o valor no mesmo meio de pagamento"}},
	{build: "1.5.0", daysAgo: 2, failures: 0, failing: []string{"Dar frete grátis acima de R$ 200", "Bloquear o cartão depois de três recusas"}},
}

type demoMove struct {
	daysAgo     int
	status      domain.BugStatus
	fixed, note string
}

type demoBug struct {
	daysAgo                       int
	title, tags                   string
	severity                      domain.Severity
	found, testCase               string
	reporter, assignee            string
	description, steps, got, want string
	evidence                      bool
	moves                         []demoMove
}

func (b demoBug) toInput() service.BugInput {
	return service.BugInput{
		Title: b.title, Tags: b.tags, Severity: b.severity, Status: domain.BugOpen, FoundVersion: b.found, Environment: "Homologação",
		Description: b.description, Steps: b.steps, Actual: b.got, Expected: b.want,
	}
}

// fixedAndClosed é a história mais comum: alguém corrige e outra pessoa confere.
func fixedAndClosed(started, solved, retested int, version string) []demoMove {
	return []demoMove{
		{started, domain.BugInProgress, "", ""},
		{solved, domain.BugResolved, version, ""},
		{retested, domain.BugClosed, "", "Retestado na " + version + ": corrigido."},
	}
}

var bugs = []demoBug{
	{daysAgo: 158, title: "Cupom vencido ainda dá desconto", tags: "checkout, cupom:rn-02", severity: domain.SeverityHigh, found: "1.0.0", testCase: "Recusar cupom vencido",
		reporter: "Bia Martins", assignee: "Caio Nunes", steps: "1. Colocar um produto no carrinho\n2. Aplicar o cupom VERAO23", got: "20% de desconto aplicado", want: "Aviso \"Cupom vencido\" e o preço cheio",
		moves: fixedAndClosed(156, 152, 150, "1.0.1")},
	{daysAgo: 158, title: "Busca sem acento não traz resultados", tags: "catálogo, busca:rn-01", severity: domain.SeverityMedium, found: "1.0.0", testCase: "Buscar sem acento e achar com acento",
		reporter: "Davi Rocha", assignee: "Caio Nunes", moves: fixedAndClosed(150, 140, 128, "1.1.0")},
	{daysAgo: 157, title: "Botão de pagar some em tela pequena", tags: "checkout, pagamento", severity: domain.SeverityCritical, found: "1.0.0", reporter: "Davi Rocha", assignee: "Caio Nunes", moves: fixedAndClosed(157, 156, 155, "1.0.1")},
	{daysAgo: 155, title: "Frete grátis não aparece com o endereço salvo", tags: "checkout, frete", severity: domain.SeverityMedium, found: "1.0.0", reporter: "Bia Martins", assignee: "Caio Nunes", moves: fixedAndClosed(148, 141, 127, "1.1.0")},
	{daysAgo: 154, title: "E-mail de confirmação chega sem o número do pedido", tags: "pedidos", severity: domain.SeverityLow, found: "1.0.0", reporter: "Duda Lopes", assignee: "Caio Nunes", moves: fixedAndClosed(145, 138, 126, "1.1.0")},
	{daysAgo: 128, title: "As parcelas somam mais que o total", tags: "checkout, pagamento:rn-02", severity: domain.SeverityCritical, found: "1.1.0", testCase: "Parcelar no cartão com parcela mínima de R$ 20",
		reporter: "Bia Martins", assignee: "Caio Nunes", moves: fixedAndClosed(128, 126, 125, "1.1.1")},
	{daysAgo: 127, title: "Total errado depois de tirar o cupom", tags: "checkout, cupom", severity: domain.SeverityHigh, found: "1.1.0", reporter: "Davi Rocha", assignee: "Caio Nunes", moves: []demoMove{
		{125, domain.BugInProgress, "", ""}, {122, domain.BugResolved, "1.1.1", ""}, {121, domain.BugOpen, "", "Ainda acontece com dois produtos no carrinho."},
		{118, domain.BugResolved, "1.1.2", ""}, {117, domain.BugClosed, "", "Retestado na 1.1.2: corrigido."},
	}},
	{daysAgo: 126, title: "E-mail de senha nova demora dez minutos", tags: "conta, login", severity: domain.SeverityMedium, found: "1.1.0", reporter: "Duda Lopes", assignee: "Caio Nunes", moves: fixedAndClosed(119, 110, 97, "1.2.0")},
	{daysAgo: 98, title: "Pix vencido continua aceitando pagamento", tags: "checkout, pagamento:rn-01", severity: domain.SeverityCritical, found: "1.2.0", testCase: "Vencer o Pix depois de 30 minutos",
		reporter: "Bia Martins", assignee: "Caio Nunes", moves: fixedAndClosed(98, 95, 94, "1.2.1")},
	{daysAgo: 97, title: "O filtro ignora o preço máximo", tags: "catálogo, busca", severity: domain.SeverityMedium, found: "1.2.0", testCase: "Filtrar por preço e marca ao mesmo tempo",
		reporter: "Davi Rocha", assignee: "Caio Nunes", moves: fixedAndClosed(90, 82, 68, "1.3.0")},
	{daysAgo: 92, title: "O cadastro aceita um CEP que não existe", tags: "conta, cadastro", severity: domain.SeverityMedium, found: "1.2.0", reporter: "Davi Rocha", assignee: "Duda Lopes", moves: []demoMove{
		{89, domain.BugNotABug, "", "O serviço de CEP estava fora do ar. A loja aceita e confere depois, como combinado."},
	}},
	{daysAgo: 68, title: "Cupom de primeira compra aceito em conta antiga", tags: "checkout, cupom:rn-04", severity: domain.SeverityHigh, found: "1.3.0", testCase: "Aceitar o cupom de primeira compra só de quem nunca comprou",
		reporter: "Bia Martins", assignee: "Caio Nunes", moves: fixedAndClosed(66, 61, 60, "1.3.1")},
	{daysAgo: 67, title: "Rastreio mostra a data no formato errado", tags: "pedidos", severity: domain.SeverityLow, found: "1.3.0", reporter: "Davi Rocha", assignee: "Caio Nunes", moves: fixedAndClosed(58, 50, 37, "1.4.0")},
	{daysAgo: 65, title: "As tentativas de senha não zeram depois de entrar", tags: "conta, login:rn-01", severity: domain.SeverityHigh, found: "1.3.0", reporter: "Bia Martins", assignee: "Caio Nunes", moves: fixedAndClosed(60, 52, 36, "1.4.0")},
	{daysAgo: 37, title: "Devolução de Pix volta como crédito na loja", tags: "pedidos, devolução:rn-02", severity: domain.SeverityCritical, found: "1.4.0", testCase: "Devolver o valor no mesmo meio de pagamento",
		reporter: "Bia Martins", assignee: "Caio Nunes", moves: fixedAndClosed(36, 33, 32, "1.4.1")},
	{daysAgo: 34, title: "Parcelamento em 10 vezes não aparece no celular", tags: "checkout, pagamento:rn-02", severity: domain.SeverityHigh, found: "1.4.0", reporter: "Davi Rocha", assignee: "Caio Nunes", moves: fixedAndClosed(31, 28, 26, "1.4.1")},
	{daysAgo: 29, title: "Aviso de volta ao estoque chega duas vezes", tags: "catálogo, produto", severity: domain.SeverityLow, found: "1.4.1", reporter: "Duda Lopes", assignee: "Caio Nunes"},
	{daysAgo: 2, title: "Frete cobrado em pedido acima de R$ 200", tags: "checkout, frete:rn-01", severity: domain.SeverityCritical, found: "1.5.0", testCase: "Dar frete grátis acima de R$ 200",
		reporter: "Bia Martins", assignee: "Caio Nunes", evidence: true,
		description: "Só acontece quando o CEP é informado antes do segundo produto.",
		steps:       "1. Colocar um produto de R$ 150,00 no carrinho\n2. Informar o CEP 01001-000\n3. Colocar um produto de R$ 60,00",
		got:         "Frete de R$ 18,90 em um pedido de R$ 210,00", want: "Frete grátis, pela RN-01 de Checkout / Frete",
		moves: []demoMove{{1, domain.BugInProgress, "", "O frete não é recalculado quando o carrinho muda."}}},
	{daysAgo: 2, title: "Cartão bloqueado libera antes de uma hora", tags: "checkout, pagamento:rn-03", severity: domain.SeverityHigh, found: "1.5.0", testCase: "Bloquear o cartão depois de três recusas",
		reporter: "Davi Rocha", assignee: "Caio Nunes", got: "O cartão volta a ser aceito depois de 10 minutos", want: "Bloqueio de uma hora"},
	{daysAgo: 1, title: "O carrinho esvazia ao trocar de aba", tags: "checkout", severity: domain.SeverityMedium, found: "1.5.0", reporter: "Davi Rocha", assignee: "Caio Nunes", moves: []demoMove{
		{0, domain.BugResolved, "1.5.1", "Pronto para reteste."},
	}},
}

type demoPage struct {
	parent, title, tags string
	author              string
	daysAgo             int
	body                string
	// change e changed registram uma mudança no sistema, feita depois.
	change, changed string
}

const paymentRules = `Pix, cartão e boleto. O pedido só é criado depois que o pagamento é aprovado; no boleto, ele fica aguardando.

## Regras de negócio

- **RN-01** O Pix vence em 30 minutos.
- **RN-02** O cartão aceita até PARCELAS parcelas, com mínimo de R$ 20 em cada uma.
- **RN-03** Depois de três recusas seguidas, o cartão fica bloqueado por uma hora.
- **RN-04** O boleto só aparece para compras acima de R$ 30.

## Situações do pagamento

| Situação | O que significa |
| --- | --- |
| Aguardando | O cliente ainda não pagou |
| Pago | O valor foi confirmado |
| Recusado | O banco não aprovou |
| Devolvido | O valor voltou para o cliente |
`

var pages = []demoPage{
	{title: "Checkout", tags: "checkout", author: "Duda Lopes", daysAgo: 160, body: `O checkout leva do carrinho ao pedido pago, em três etapas: entrega, pagamento e revisão.

## Quem usa

Todo cliente com um produto no carrinho. O Atendimento vê o carrinho pelo painel, mas não compra por ninguém.

## Regras de negócio

- **RN-01** O cliente precisa entrar na conta antes de pagar.
- **RN-02** O estoque é reservado por 30 minutos quando o pagamento começa.
- **RN-03** O carrinho guarda os itens por 7 dias.

## Do que depende

Estoque, cálculo de frete e o serviço de pagamento.
`},
	{parent: "Checkout", title: "Cupom de desconto", tags: "checkout, cupom", author: "Duda Lopes", daysAgo: 160, body: `O cliente digita um código no carrinho e paga menos. O marketing cria os cupons no painel, com validade e limite de uso.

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
`},
	{parent: "Checkout", title: "Frete", tags: "checkout, frete", author: "Duda Lopes", daysAgo: 158, body: `O frete aparece assim que o cliente informa o CEP, e muda quando o carrinho muda.

## Regras de negócio

- **RN-01** O frete é grátis acima de R$ 200 em produtos, depois do desconto.
- **RN-02** Quando o CEP não tem entrega, o cliente escolhe uma loja para retirar.
- **RN-03** O prazo conta em dias úteis, a partir do pagamento.
`},
	{parent: "Checkout", title: "Pagamento", tags: "checkout, pagamento", author: "Caio Nunes", daysAgo: 157, body: strings.Replace(paymentRules, "PARCELAS", "6", 1),
		change: "O parcelamento passou de 6 para 10 vezes.", changed: strings.Replace(paymentRules, "PARCELAS", "10", 1)},
	{title: "Catálogo", tags: "catálogo", author: "Duda Lopes", daysAgo: 150},
	{parent: "Catálogo", title: "Busca", tags: "busca, catálogo", author: "Caio Nunes", daysAgo: 150, body: `A busca procura no nome, na marca e na descrição do produto.

## Regras de negócio

- **RN-01** A busca ignora acentos e maiúsculas.
- **RN-02** O produto sem estoque aparece no fim da lista.
- **RN-03** A busca sem resultado sugere até quatro produtos parecidos.
`},
	{title: "Conta", tags: "conta", author: "Duda Lopes", daysAgo: 200},
	{parent: "Conta", title: "Entrada", tags: "conta, login", author: "Caio Nunes", daysAgo: 200, body: `O cliente entra com e-mail e senha. Quem esquece a senha recebe um link por e-mail.

## Regras de negócio

- **RN-01** Cinco tentativas erradas bloqueiam a conta por 15 minutos.
- **RN-02** O link de senha nova vale por uma hora.
- **RN-03** Com "Continuar conectado" marcado, a conta fica aberta por 30 dias.
`},
	{title: "Pedidos", tags: "pedidos", author: "Duda Lopes", daysAgo: 120},
	{parent: "Pedidos", title: "Troca e devolução", tags: "devolução, pedidos", author: "Duda Lopes", daysAgo: 120, body: `O cliente pede a troca ou a devolução pela página do pedido. O Atendimento aprova no painel.

## Regras de negócio

- **RN-01** A troca pode ser pedida até 30 dias depois da entrega.
- **RN-02** O valor volta pelo mesmo meio de pagamento.
- **RN-03** Produto com defeito não paga frete de volta.
`},
}

var proposal = service.DocDraft{
	Path: "Checkout / Frete", Note: "A retirada na loja ganhou prazo, segundo o código da entrega.",
	Body: `O frete aparece assim que o cliente informa o CEP, e muda quando o carrinho muda.

## Regras de negócio

- **RN-01** O frete é grátis acima de R$ 200 em produtos, depois do desconto.
- **RN-02** Quando o CEP não tem entrega, o cliente escolhe uma loja para retirar.
- **RN-03** O prazo conta em dias úteis, a partir do pagamento.
- **RN-04** O produto fica guardado na loja por 10 dias.

## Dúvidas em aberto

- [ ] O que acontece com o pedido que ninguém retira?
`,
}
