// Campo de tags: sugere as do registro do projeto enquanto a pessoa digita e
// avisa quando a tag é nova. Sem ele, o campo continua aceitando texto separado
// por vírgula.
(function () {
  "use strict";

  var LIMIT = 8;

  // "cartao" acha "cartão": é justamente a grafia diferente que cria tag repetida.
  function plain(text) {
    return text.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().trim();
  }

  function setup(field) {
    var input = field.querySelector("input");
    var popover = field.querySelector("[data-tag-popover]");
    var list = popover.querySelector("ul");
    var fresh = popover.querySelector("[data-tag-new]");
    var option = field.querySelector("[data-tag-option]");
    var tags = (JSON.parse(field.dataset.suggestions) || []).map(function (tag) {
      return { name: tag.name, hint: tag.hint || "", key: plain(tag.name), text: plain(tag.name + " " + (tag.hint || "")) };
    });
    var shown = [];
    var active = -1;

    // token é o trecho entre vírgulas onde o cursor está.
    function token() {
      var caret = input.selectionStart;
      var start = input.value.lastIndexOf(",", caret - 1) + 1;
      var end = input.value.indexOf(",", caret);
      if (caret === 0) start = 0;
      if (end < 0) end = input.value.length;
      return { start: start, end: end, text: input.value.slice(start, end).trim() };
    }

    function others(current) {
      return (input.value.slice(0, current.start) + "," + input.value.slice(current.end))
        .split(",")
        .map(function (tag) { return tag.trim().toLowerCase(); })
        .filter(Boolean);
    }

    // Quem começa pelo que foi digitado vem antes de quem só contém.
    function matches(current) {
      var query = plain(current.text);
      var used = others(current);
      var first = [];
      var rest = [];
      tags.forEach(function (tag) {
        if (used.indexOf(tag.name) >= 0) return;
        if (tag.key.indexOf(query) === 0) first.push(tag);
        else if (tag.text.indexOf(query) >= 0) rest.push(tag);
      });
      return first.concat(rest).slice(0, LIMIT);
    }

    function open() {
      var current = token();
      var name = current.text.toLowerCase();
      shown = matches(current);
      // Com a tag já escrita por inteiro, sugerir ela mesma só atrapalha.
      if (shown.length === 1 && shown[0].name === name) shown = [];

      list.textContent = "";
      shown.forEach(function (tag, i) {
        var item = option.content.firstElementChild.cloneNode(true);
        item.id = list.id + "-" + i;
        item.querySelector("[data-name]").textContent = tag.name;
        var hint = item.querySelector("[data-hint]");
        if (tag.hint) hint.textContent = tag.hint;
        else hint.remove();
        // mousedown, e não click: o campo não pode perder o foco antes.
        item.addEventListener("mousedown", function (event) {
          event.preventDefault();
          choose(i);
        });
        list.appendChild(item);
      });

      var known = !name || tags.some(function (tag) { return tag.name === name; });
      fresh.textContent = known ? "" : fresh.dataset.text.replace("{tag}", name);
      fresh.style.display = known ? "none" : "";

      highlight(-1);
      toggle(shown.length > 0 || !known);
    }

    function toggle(visible) {
      popover.style.display = visible ? "" : "none";
      input.setAttribute("aria-expanded", String(visible && shown.length > 0));
      if (!visible) highlight(-1);
    }

    function isOpen() {
      return popover.style.display !== "none";
    }

    function highlight(index) {
      active = index;
      Array.prototype.forEach.call(list.children, function (item, i) {
        item.setAttribute("aria-selected", String(i === index));
      });
      if (index < 0) {
        input.removeAttribute("aria-activedescendant");
        return;
      }
      input.setAttribute("aria-activedescendant", list.children[index].id);
      list.children[index].scrollIntoView({ block: "nearest" });
    }

    function choose(index) {
      var current = token();
      var before = input.value.slice(0, current.start).replace(/\s+$/, "");
      var after = input.value.slice(current.end).replace(/^,?\s*/, "");
      var head = (before ? before + " " : "") + shown[index].name + ", ";
      input.value = head + after;
      input.setSelectionRange(head.length, head.length);
      toggle(false);
      // Avisa o formulário de que há algo a salvar, sem reabrir a lista.
      choosing = true;
      input.dispatchEvent(new Event("input", { bubbles: true }));
      choosing = false;
    }
    var choosing = false;

    input.addEventListener("input", function () {
      if (!choosing) open();
    });
    input.addEventListener("click", open);
    input.addEventListener("blur", function () { toggle(false); });
    input.addEventListener("keydown", function (event) {
      if (event.isComposing) return;
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        if (!isOpen()) open();
        if (!shown.length) return;
        var step = event.key === "ArrowDown" ? 1 : -1;
        var start = active < 0 && step < 0 ? 0 : active;
        highlight((start + step + shown.length) % shown.length);
      } else if (event.key === "Enter" && isOpen() && active >= 0) {
        // Sem sugestão marcada, o Enter envia o formulário como sempre.
        event.preventDefault();
        choose(active);
      } else if (event.key === "Escape" && isOpen()) {
        event.preventDefault();
        event.stopPropagation();
        toggle(false);
      }
    });
  }

  document.querySelectorAll("[data-tag-field]").forEach(setup);
})();
