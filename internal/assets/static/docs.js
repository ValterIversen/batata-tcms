// Editor da documentação: botões de formatação, prévia, imagens coladas e aviso
// antes de perder o texto. Sem ele, o formulário continua funcionando.
(function () {
  "use strict";

  var form = document.querySelector("[data-doc-form]");
  if (!form) return;

  var body = form.querySelector("[data-doc-body]");
  var preview = form.querySelector("[data-doc-preview]");
  var error = form.querySelector("[data-doc-error]");
  var csrf = form.querySelector('input[name="_csrf"]').value;

  // insert troca a seleção pelo texto. O execCommand é o único jeito de o
  // Ctrl+Z continuar funcionando; onde ele não existe, o valor muda direto.
  function insert(text) {
    body.focus();
    // Com a prévia aberta o campo está escondido e não recebe o foco.
    var focused = document.activeElement === body;
    if (!focused || !document.execCommand(text ? "insertText" : "delete", false, text)) {
      body.setRangeText(text, body.selectionStart, body.selectionEnd, "end");
      body.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  function selected() {
    return body.value.slice(body.selectionStart, body.selectionEnd);
  }

  // wrap põe a marcação em volta da seleção. Sem seleção, o cursor fica no meio.
  function wrap(before, after) {
    var start = body.selectionStart;
    var text = selected();
    insert(before + text + after);
    if (!text) body.setSelectionRange(start + before.length, start + before.length);
  }

  // prefixLines formata as linhas inteiras que a seleção toca.
  function prefixLines(prefix) {
    var start = body.value.lastIndexOf("\n", body.selectionStart - 1) + 1;
    var end = body.value.indexOf("\n", body.selectionEnd);
    if (end < 0) end = body.value.length;

    var lines = body.value.slice(start, end).split("\n");
    body.setSelectionRange(start, end);
    insert(
      lines
        .map(function (line, i) {
          return (typeof prefix === "function" ? prefix(i) : prefix) + line;
        })
        .join("\n"),
    );
  }

  // block põe um trecho em linhas próprias.
  function block(text) {
    var before = body.value.slice(0, body.selectionStart);
    var gap = before === "" || before.endsWith("\n\n") ? "" : before.endsWith("\n") ? "\n" : "\n\n";
    insert(gap + text + "\n");
  }

  var tools = {
    heading: function () { prefixLines("## "); },
    bold: function () { wrap("**", "**"); },
    italic: function () { wrap("_", "_"); },
    list: function () { prefixLines("- "); },
    numbered: function () { prefixLines(function (i) { return i + 1 + ". "; }); },
    task: function () { prefixLines("- [ ] "); },
    quote: function () { prefixLines("> "); },
    code: function () {
      if (selected().indexOf("\n") >= 0) block("```\n" + selected() + "\n```");
      else wrap("`", "`");
    },
    table: function () { block("|  |  |\n| --- | --- |\n|  |  |"); },
    link: function () { wrap("[", "](https://)"); },
  };

  form.querySelectorAll("[data-doc-tool]").forEach(function (button) {
    button.addEventListener("click", function () {
      tools[button.dataset.docTool]();
    });
  });

  body.addEventListener("keydown", function (event) {
    if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey) return;
    var tool = { b: "bold", i: "italic", k: "link" }[event.key.toLowerCase()];
    if (!tool) return;
    event.preventDefault();
    tools[tool]();
  });

  var pages = form.querySelector("[data-doc-page]");
  if (pages) {
    pages.addEventListener("change", function () {
      if (pages.value) insert(pages.value);
      pages.value = "";
    });
  }

  var tags = form.querySelector('input[name="tags"]');
  form.querySelectorAll("[data-doc-tag]").forEach(function (button) {
    button.addEventListener("click", function () {
      var current = tags.value.split(",").map(function (tag) { return tag.trim(); }).filter(Boolean);
      if (current.indexOf(button.dataset.docTag) < 0) current.push(button.dataset.docTag);
      tags.value = current.join(", ");
      dirty = true;
    });
  });

  form.querySelector("[data-doc-preview-button]").addEventListener("click", function () {
    var data = new FormData();
    data.set("body", body.value);
    send(form.dataset.previewUrl, data).then(function (html) {
      preview.innerHTML = html;
    });
  });

  function send(url, data) {
    return fetch(url, {
      method: "POST",
      body: data,
      headers: { "X-CSRF-Token": csrf },
      credentials: "same-origin",
    }).then(function (response) {
      return response.text().then(function (text) {
        if (response.ok) return text;
        // 422 traz o motivo já traduzido; o resto é uma página de erro.
        throw new Error(response.status === 422 ? text : "");
      });
    });
  }

  function upload(file) {
    var mark = "![" + form.dataset.uploading + " " + file.name + "]()";
    error.hidden = true;
    insert(mark);

    var data = new FormData();
    data.set("file", file, file.name || "imagem.png");
    send(form.dataset.uploadUrl, data)
      .catch(function (reason) {
        error.textContent = reason.message || form.dataset.uploadFailed;
        error.hidden = false;
        return "";
      })
      .then(function (markdown) {
        replace(mark, markdown);
      });
  }

  // replace troca um trecho e devolve o cursor e o foco para onde a pessoa está,
  // que pode ter continuado a escrever.
  function replace(old, text) {
    var at = body.value.indexOf(old);
    if (at < 0) return;
    var end = at + old.length;
    var cursor = [body.selectionStart, body.selectionEnd].map(function (position) {
      return position < end ? Math.min(position, at + text.length) : position + text.length - old.length;
    });
    var active = document.activeElement;
    body.setSelectionRange(at, end);
    insert(text);
    body.setSelectionRange(cursor[0], cursor[1]);
    active.focus();
  }

  function uploadAll(files) {
    var images = Array.from(files || []).filter(function (file) {
      return file.type.startsWith("image/");
    });
    images.forEach(upload);
    return images.length > 0;
  }

  body.addEventListener("paste", function (event) {
    if (uploadAll(event.clipboardData.files)) event.preventDefault();
  });
  body.addEventListener("dragover", function (event) {
    if (event.dataTransfer.types.includes("Files")) event.preventDefault();
  });
  body.addEventListener("drop", function (event) {
    if (uploadAll(event.dataTransfer.files)) event.preventDefault();
  });
  var picker = form.querySelector("[data-doc-image]");
  picker.addEventListener("change", function () {
    uploadAll(picker.files);
    picker.value = "";
  });

  var dirty = false;
  form.addEventListener("input", function (event) {
    if (event.target.name) dirty = true;
  });
  form.addEventListener("submit", function () {
    dirty = false;
  });
  window.addEventListener("beforeunload", function (event) {
    if (dirty) event.preventDefault();
  });
})();
