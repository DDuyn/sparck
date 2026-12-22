// Comportamiento de cliente: resaltado de código, diagramas mermaid y árbol
// de navegación sincronizado con la URL. La navegación en sí la hace htmx.
(function () {
  "use strict";

  // --- Tema: alterna claro/oscuro y recuerda la preferencia -----------------
  function currentTheme() {
    var set = document.documentElement.dataset.theme;
    if (set) return set;
    return window.matchMedia && matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  document.addEventListener("click", function (e) {
    if (!e.target.closest || !e.target.closest("#theme-toggle")) return;
    var next = currentTheme() === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    try { localStorage.setItem("theme", next); } catch (err) {}
  });

  // --- Copiar: el botón «Copiar» deja en el portapapeles el comando de su atributo data-copy.
  // Sin JavaScript el botón no se muestra y el comando sigue visible y seleccionable.
  document.addEventListener("click", function (e) {
    var btn = e.target.closest && e.target.closest("[data-copy]");
    if (!btn || !navigator.clipboard) return;
    navigator.clipboard.writeText(btn.dataset.copy).then(function () {
      var label = btn.lastChild;
      var old = label.textContent;
      label.textContent = "Copiado";
      setTimeout(function () { label.textContent = old; }, 1500);
    });
  });

  // --- Árbol: marca el documento actual y despliega su rama --------------------
  function syncTree() {
    var tree = document.getElementById("tree");
    if (!tree) return;
    tree.querySelectorAll("a[aria-current]").forEach(function (a) {
      a.removeAttribute("aria-current");
    });
    var current = Array.prototype.find.call(tree.querySelectorAll("a"), function (a) {
      return a.pathname === location.pathname;
    });
    if (!current) return;
    current.setAttribute("aria-current", "page");
    for (var el = current.parentElement; el && el !== tree; el = el.parentElement) {
      if (el.tagName === "DETAILS") el.open = true;
    }
    current.scrollIntoView({ block: "nearest" });
  }

  // --- Mermaid: se descarga solo si algún documento trae diagramas -----------
  var mermaidReady = null;
  function loadMermaid() {
    if (!mermaidReady) {
      mermaidReady = new Promise(function (resolve, reject) {
        var s = document.createElement("script");
        s.src = "/static/vendor/mermaid.min.js";
        s.onload = function () {
          window.mermaid.initialize({ startOnLoad: false, securityLevel: "strict" });
          resolve(window.mermaid);
        };
        s.onerror = reject;
        document.head.appendChild(s);
      });
    }
    return mermaidReady;
  }

  // --- Contenido nuevo (carga inicial y cada intercambio de htmx) ------------
  function enhance(root) {
    if (window.hljs) {
      root.querySelectorAll("pre code:not(.language-mermaid)").forEach(function (code) {
        window.hljs.highlightElement(code);
      });
    }
    var diagrams = root.querySelectorAll("pre > code.language-mermaid");
    if (diagrams.length === 0) return;
    loadMermaid().then(function (mermaid) {
      var nodes = [];
      diagrams.forEach(function (code) {
        var pre = document.createElement("pre");
        pre.className = "mermaid";
        pre.textContent = code.textContent;
        code.parentElement.replaceWith(pre);
        nodes.push(pre);
      });
      return mermaid.run({ nodes: nodes });
    }).catch(function (err) {
      console.error("mermaid:", err);
    });
  }

  // --- Salto a la sección: htmx no resuelve anclas con letras no ASCII --------
  function scrollToHash() {
    if (!location.hash) return;
    var id;
    try {
      id = decodeURIComponent(location.hash.slice(1));
    } catch (_) {
      return; // hash mal formado (p. ej. "#%E0%A4%A"): no hay sección a la que saltar
    }
    var el = document.getElementById(id);
    if (el) el.scrollIntoView();
  }

  // --- Búsqueda: al volver atrás, la caja refleja la URL --------------------------
  // htmx restaura una instantánea del DOM, y esta no incluye lo que el usuario
  // escribió (solo el valor con el que se pintó la página).
  function syncSearchBox() {
    var form = document.getElementById("searchform");
    if (!form || location.pathname !== "/search") return;
    var params = new URLSearchParams(location.search);
    ["q", "source", "type", "spec"].forEach(function (name) {
      if (form.elements[name]) form.elements[name].value = params.get(name) || "";
    });
    var filters = form.querySelector("details.filters");
    if (filters) filters.open = params.has("source") || params.has("type") || params.has("spec");
  }

  // --- Atajos: "/" y Ctrl/Cmd+K enfocan la búsqueda; Esc la suelta -----------
  document.addEventListener("keydown", function (e) {
    var q = document.getElementById("q");
    if (!q || e.isComposing || !e.key) return;
    var typing = /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName) || e.target.isContentEditable;
    var slash = e.key === "/" && !typing && !e.ctrlKey && !e.metaKey && !e.altKey;
    var ctrlK = (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k";
    if (slash || ctrlK) {
      e.preventDefault();
      q.focus();
      q.select();
    } else if (e.key === "Escape" && document.activeElement === q) {
      q.blur();
    }
  });

  // --- Personaje: al volver atrás, la instantánea trae el que había al salir ----
  // El botón flotante queda fuera de ella, así que lleva el vigente.
  function syncCharacter() {
    var current = document.querySelector("#librarian-button .character");
    if (!current) return;
    document.querySelectorAll(".page-head > .character").forEach(function (old) {
      old.replaceWith(current.cloneNode(true));
    });
    var option = document.getElementById("character-" + current.dataset.character);
    if (option) option.checked = true;
  }

  // Al elegirlo en Ajustes, el del botón flotante saluda.
  var greeting = null;
  document.addEventListener("htmx:oobAfterSwap", function (e) {
    var button = e.detail.target;
    if (!button || button.id !== "librarian-button") return;
    clearTimeout(greeting);
    button.setAttribute("data-greeting", "");
    greeting = setTimeout(function () { button.removeAttribute("data-greeting"); }, 1200);
  });

  document.addEventListener("DOMContentLoaded", function () {
    window.htmx.onLoad(enhance); // se ejecuta en la carga inicial y tras cada swap
    syncTree();
  });
  // Contenido que no pinta htmx: la Respuesta mientras se escribe.
  document.addEventListener("sparck:content", function (e) { enhance(e.target); });
  document.addEventListener("htmx:afterSettle", function () {
    syncTree();
    scrollToHash();
  });
  document.addEventListener("htmx:historyRestore", function () {
    syncTree();
    syncSearchBox();
    syncCharacter();
  });
})();
