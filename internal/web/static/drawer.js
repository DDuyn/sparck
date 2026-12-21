// Cajón de navegación en pantallas estrechas: el botón #nav-toggle abre la
// barra lateral; se cierra con Esc, tocando fuera y al navegar.
(function () {
  "use strict";

  function toggle() { return document.getElementById("nav-toggle"); }

  function setOpen(open) {
    var btn = toggle();
    if (!btn) return;
    document.documentElement.classList.toggle("nav-open", open);
    btn.setAttribute("aria-expanded", open ? "true" : "false");
    btn.setAttribute("aria-label", open ? "Cerrar el menú" : "Abrir el menú");
  }

  function isOpen() { return document.documentElement.classList.contains("nav-open"); }

  document.addEventListener("click", function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    if (t.closest("#nav-toggle")) {
      setOpen(!isOpen());
    } else if (isOpen() && (t.closest("#tree a, .topnav a") || !t.closest("#sidebar"))) {
      setOpen(false); // al navegar o al tocar fuera
    }
  });

  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && isOpen()) {
      setOpen(false);
      var btn = toggle();
      if (btn) btn.focus();
    }
  });

  // Tras cualquier intercambio de htmx (navegación, búsqueda) el cajón se cierra
  // salvo mientras se escribe en el buscador, que vive en la barra superior.
  document.addEventListener("htmx:afterSettle", function () {
    if (isOpen() && document.activeElement !== document.getElementById("q")) setOpen(false);
  });
})();
