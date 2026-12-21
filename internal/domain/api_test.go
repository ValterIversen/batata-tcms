package domain

import "testing"

func TestParseCaseKey(t *testing.T) {
	cases := map[string]struct {
		want int64
		ok   bool
	}{
		"APP-12":  {12, true},
		"app-12":  {12, true},
		"12":      {12, true},
		" APP-7 ": {7, true},
		"APP-":    {0, false},
		"":        {0, false},
		"APP-0":   {0, false},
		"WEB-12":  {0, false}, // prefixo de outro projeto
		"12a":     {0, false},
	}

	for input, expected := range cases {
		got, ok := ParseCaseKey("APP", input)
		if ok != expected.ok || got != expected.want {
			t.Errorf("ParseCaseKey(%q) = %d,%v — esperado %d,%v", input, got, ok, expected.want, expected.ok)
		}
	}
}

func TestWebhookSubscribes(t *testing.T) {
	// Sem eventos escolhidos, recebe tudo.
	todos := Webhook{}
	for _, event := range WebhookEvents {
		if !todos.Subscribes(event) {
			t.Errorf("webhook sem filtro deveria receber %q", event)
		}
	}

	so := Webhook{Events: []WebhookEvent{EventExecutionClosed}}
	if !so.Subscribes(EventExecutionClosed) {
		t.Error("deveria receber o evento assinado")
	}
	if so.Subscribes(EventBugCreated) {
		t.Error("não deveria receber evento que não assinou")
	}
}

func TestEncodeDecodeEvents(t *testing.T) {
	encoded := EncodeEvents([]WebhookEvent{EventExecutionClosed, EventBugCreated})
	if encoded != "execution.closed,bug.created" {
		t.Fatalf("codificação inesperada: %q", encoded)
	}

	decoded := DecodeEvents(encoded)
	if len(decoded) != 2 || decoded[0] != EventExecutionClosed {
		t.Fatalf("decodificação inesperada: %v", decoded)
	}

	// Entradas desconhecidas são descartadas.
	if got := DecodeEvents("execution.closed, inventado ,bug.created"); len(got) != 2 {
		t.Errorf("eventos desconhecidos deveriam ser ignorados, obtido %v", got)
	}
	if got := DecodeEvents(""); len(got) != 0 {
		t.Errorf("lista vazia esperada, obtida %v", got)
	}
}

func TestValidWebhookURL(t *testing.T) {
	validos := []string{"https://hooks.slack.com/x", "http://localhost:9000/hook"}
	for _, url := range validos {
		if !ValidWebhookURL(url) {
			t.Errorf("%q deveria ser válido", url)
		}
	}

	invalidos := []string{"", "   ", "ftp://arquivo", "javascript:alert(1)", "hooks.slack.com"}
	for _, url := range invalidos {
		if ValidWebhookURL(url) {
			t.Errorf("%q deveria ser recusado", url)
		}
	}
}

func TestAPITokenState(t *testing.T) {
	ativo := APIToken{}
	if !ativo.Active() {
		t.Error("token sem revogação deveria estar ativo")
	}
	if ativo.Used() {
		t.Error("token novo não foi usado")
	}
}

func TestParseBugKey(t *testing.T) {
	for input, want := range map[string]int64{"APP-B7": 7, "app-b7": 7, "B7": 7, "7": 7, "APP-BB": 0, "": 0} {
		if got, _ := ParseBugKey("APP", input); got != want {
			t.Errorf("ParseBugKey(%q) = %d, esperado %d", input, got, want)
		}
	}
}
