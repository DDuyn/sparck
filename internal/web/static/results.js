// Teclado en los resultados de búsqueda: ↓/↑ mueven la selección (desde la caja
// de búsqueda o fuera de un campo de texto) y Enter abre el resultado
// seleccionado. La selección se reinicia en cada intercambio de htmx.
(function () {
  "use strict";

  var selected = -1;

  function items() {
    return Array.prototype.slice.call(document.querySelectorAll(".result-list .result"));
  }

  function clear() {
    selected = -1;
    document.querySelectorAll(".result.selected").forEach(function (el) {
      el.classList.remove("selected");
      el.removeAttribute("aria-current");
    });
  }

  function select(list, index) {
    clear();
    selected = index;
    var el = list[index];
    el.classList.add("selected");
    el.setAttribute("aria-current", "true");
    el.scrollIntoView({ block: "nearest" });
  }

  function inTextField(target) {
    return /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName) || target.isContentEditable;
  }

  document.addEventListener("keydown", function (e) {
    if (e.isComposing || !e.key || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    var search = document.getElementById("q");
    var fromSearch = !!search && e.target === search;
    if (inTextField(e.target) && !fromSearch) return;

    var list = items();
    if (list.length === 0) return;

    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      var next = e.key === "ArrowDown" ? selected + 1 : selected - 1;
      if (next < 0) next = 0;
      if (next > list.length - 1) next = list.length - 1;
      select(list, next);
    } else if (e.key === "Enter" && selected >= 0 && list[selected]) {
      // Sobre un enlace o un botón enfocado, Enter conserva su efecto normal.
      if (/^(A|BUTTON|SUMMARY)$/.test(e.target.tagName)) return;
      var link = list[selected].querySelector("[data-result-link]");
      if (!link) return;
      e.preventDefault();
      link.click();
    }
  });

  document.addEventListener("htmx:afterSwap", clear);
  document.addEventListener("htmx:historyRestore", clear);
})();
