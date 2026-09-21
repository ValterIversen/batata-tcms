// Arrastar e soltar da árvore de casos de teste.
//
// Itens arrastáveis declaram data-drag-kind ("case" ou "suite") e data-drag-id.
// Alvos declaram data-drop-suite com o id da suíte de destino ("0" = raiz).
// O move é enviado ao servidor e a página recarrega para refletir a nova
// ordem — mais simples e confiável do que remontar a árvore no navegador.
(function () {
  "use strict";

  var dragged = null;

  function csrfToken() {
    var match = document.cookie.match(/(?:^|;\s*)batata_csrf=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : "";
  }

  function targetOf(element) {
    return element.closest("[data-drop-suite]");
  }

  document.addEventListener("dragstart", function (event) {
    var item = event.target.closest("[data-drag-kind]");
    if (!item) return;

    dragged = { kind: item.dataset.dragKind, id: item.dataset.dragId };
    item.classList.add("opacity-50");

    event.dataTransfer.effectAllowed = "move";
    // Alguns navegadores exigem que algo seja escrito no dataTransfer.
    event.dataTransfer.setData("text/plain", dragged.kind + ":" + dragged.id);
  });

  document.addEventListener("dragend", function (event) {
    var item = event.target.closest("[data-drag-kind]");
    if (item) item.classList.remove("opacity-50");
    clearHighlight();
    dragged = null;
  });

  document.addEventListener("dragover", function (event) {
    if (!dragged) return;

    var target = targetOf(event.target);
    if (!target) return;

    // Soltar a suíte sobre ela mesma não faz nada.
    if (dragged.kind === "suite" && target.dataset.dropSuite === dragged.id) return;

    event.preventDefault();
    event.dataTransfer.dropEffect = "move";

    clearHighlight();
    target.classList.add("ring-2", "ring-brand");
  });

  document.addEventListener("dragleave", function (event) {
    var target = targetOf(event.target);
    if (target) target.classList.remove("ring-2", "ring-brand");
  });

  document.addEventListener("drop", function (event) {
    if (!dragged) return;

    var target = targetOf(event.target);
    if (!target) return;

    event.preventDefault();
    clearHighlight();

    var suiteID = target.dataset.dropSuite;
    var item = dragged;
    dragged = null;

    if (item.kind === "suite" && suiteID === item.id) return;

    var body = new URLSearchParams();
    body.set("_csrf", csrfToken());
    body.set("suite_id", suiteID);

    var url =
      item.kind === "case"
        ? target.dataset.dropCaseUrl.replace("__id__", item.id)
        : target.dataset.dropSuiteUrl.replace("__id__", item.id);

    fetch(url, {
      method: "POST",
      body: body,
      headers: { "X-CSRF-Token": csrfToken() },
      credentials: "same-origin",
    }).then(function (response) {
      if (response.ok) {
        window.location.reload();
      }
    });
  });

  function clearHighlight() {
    document.querySelectorAll("[data-drop-suite]").forEach(function (element) {
      element.classList.remove("ring-2", "ring-brand");
    });
  }
})();
