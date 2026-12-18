// Comportamiento de cliente: resaltado de código, diagramas mermaid y árbol
// de navegación sincronizado con la URL. La navegación en sí la hace htmx.
(function () {
  "use strict";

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

  document.addEventListener("DOMContentLoaded", function () {
    window.htmx.onLoad(enhance); // se ejecuta en la carga inicial y tras cada swap
    syncTree();
  });
  document.addEventListener("htmx:afterSettle", syncTree);
  document.addEventListener("htmx:historyRestore", syncTree);
})();
