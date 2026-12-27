// Arrastar e soltar das árvores de casos de teste e de documentação.
//
// Itens arrastáveis declaram data-drag-kind ("case", "suite" ou "doc") e
// data-drag-id. Alvos declaram data-drop-target com o id do destino ("0" = raiz)
// e, para cada tipo que aceitam, o endereço em data-drop-<tipo>-url, nele mesmo
// ou num elemento acima.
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
    return element.closest("[data-drop-target]");
  }

  // Soltar algo sobre ele mesmo não faz nada.
  function onItself(target) {
    return dragged.kind !== "case" && target.dataset.dropTarget === dragged.id;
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

    if (onItself(target)) return;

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

    if (onItself(target)) {
      dragged = null;
      return;
    }
    var item = dragged;
    dragged = null;

    var body = new URLSearchParams();
    body.set("_csrf", csrfToken());
    body.set(item.kind === "doc" ? "parent_id" : "suite_id", target.dataset.dropTarget);

    var url = dropURL(target, item.kind);
    if (!url) return;
    url = url.replace("__id__", item.id);

    fetch(url, {
      method: "POST",
      body: body,
      headers: { "X-CSRF-Token": csrfToken() },
      credentials: "same-origin",
      // Um destino recusado responde com redirecionamento e uma mensagem. Quem
      // precisa mostrá-la é a página recarregada, e não este pedido.
      redirect: "manual",
    }).then(function (response) {
      if (response.ok || response.type === "opaqueredirect") {
        window.location.reload();
      }
    });
  });

  // O endereço fica no próprio alvo ou num elemento acima dele, quando todos
  // os alvos de uma árvore usam o mesmo.
  function dropURL(target, kind) {
    var attribute = "data-drop-" + kind + "-url";
    var holder = target.closest("[" + attribute + "]");
    return holder ? holder.getAttribute(attribute) : "";
  }

  function clearHighlight() {
    document.querySelectorAll("[data-drop-target]").forEach(function (element) {
      element.classList.remove("ring-2", "ring-brand");
    });
  }
})();
