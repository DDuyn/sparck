// El Bibliotecario flotante: su botón abre un panel para preguntar sin salir de la
// página. El panel vive fuera de lo que htmx cambia al navegar, así que la Conversación
// sigue abierta mientras se leen los Documentos citados. Preguntar es de ask.js.
(function () {
  "use strict";
  if (!window.fetch) return;

  function button() { return document.getElementById("librarian-button"); }
  function panel() { return document.getElementById("ask-panel"); }
  function find(selector) { return panel().querySelector(selector); }

  var follow = true; // acompañar la Respuesta en curso; se deja si se desplaza a mano

  function focusQuestion() {
    var field = find("[name=question]");
    if (field) field.focus();
  }

  // load pide una Conversación vacía: sin nada guardado, «Abrir en la página» lleva a /ask.
  function load() {
    find(".ask-expand").setAttribute("href", "/ask");
    var body = find(".ask-panel-body");
    return fetch("/ask/panel")
      .then(function (response) {
        if (!response.ok) throw new Error("HTTP " + response.status);
        return response.text();
      })
      .then(function (html) {
        body.innerHTML = html;
        if (window.htmx) window.htmx.process(body);
      })
      .catch(function (err) {
        console.error("ask panel:", err);
        body.innerHTML = '<p class="notice notice-warn" role="alert">No se pudo abrir. Comprueba que Sparck sigue en marcha y vuelve a intentarlo.</p>';
      });
  }

  function open() {
    panel().hidden = false;
    button().hidden = true;
    button().setAttribute("aria-expanded", "true");
    document.dispatchEvent(new CustomEvent("sparck:panel-open"));
    // Con una Conversación o una pregunta a medias se deja como estaba; si no, se pide
    // otra vez, por si ha cambiado el Proveedor.
    var field = find("[name=question]");
    if (find(".ask-result") || (field && field.value)) return focusQuestion();
    find(".ask-close").focus();
    load().then(focusQuestion);
  }

  function close() {
    panel().hidden = true;
    button().hidden = false;
    button().setAttribute("aria-expanded", "false");
    button().focus();
  }

  function stopAnswer() {
    var stop = find(".ask-stop");
    if (stop && !stop.hidden) stop.click();
  }

  // Si el panel muestra la conversación que se acaba de borrar, se vacía.
  document.addEventListener("htmx:beforeSwap", function (e) {
    var from = e.detail.requestConfig.elt;
    if (!from.classList.contains("delete-form") || e.detail.xhr.status !== 200) return;
    var field = find("[name=conversation]");
    var deleted = from.dataset.conversation; // vacío: todas
    if (!field || !field.value || (deleted && field.value !== deleted)) return;
    stopAnswer();
    load();
  });

  // En la captura, antes que los enlaces de htmx.
  document.addEventListener("click", function (e) {
    var t = e.target;
    if (!t.closest || e.ctrlKey || e.metaKey || e.shiftKey || e.button) return;
    var action = null;
    if (t.closest("#librarian-button")) action = open;
    else if (t.closest("#ask-panel .ask-close")) action = close;
    else if (t.closest("#ask-panel .ask-new")) action = function () { stopAnswer(); load().then(focusQuestion); };
    // «Abrir en la página» es un enlace: antes de seguirlo, se para la Respuesta.
    if (t.closest("#ask-panel .ask-expand")) stopAnswer();
    if (action) {
      e.preventDefault();
      e.stopPropagation();
      action();
    } else if (t.closest("#ask-panel a") && window.matchMedia("(max-width: 600px)").matches) {
      close(); // en el móvil el panel tapa el Documento que se abre
    }
  }, true);

  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && !e.defaultPrevented && e.target.closest && e.target.closest("#ask-panel")) close();
    if (e.key === " " && e.target.id === "librarian-button") {
      e.preventDefault();
      open();
    }
  });

  // La pregunta en curso queda arriba y su Respuesta crece debajo.
  function showLast() {
    var output = find(".ask-output");
    if (follow && output && output.lastElementChild) output.scrollTop = output.lastElementChild.offsetTop;
  }
  document.addEventListener("submit", function (e) {
    if (!e.target.closest("#ask-panel")) return;
    follow = true;
    setTimeout(showLast); // cuando ask.js ya la ha pintado
  });
  document.addEventListener("sparck:content", function (e) {
    if (e.target.closest("#ask-panel")) showLast();
  });
  ["wheel", "touchmove", "keydown"].forEach(function (type) {
    document.addEventListener(type, function (e) {
      if (e.target.closest && e.target.closest("#ask-panel .ask-output")) follow = false;
    }, { passive: true });
  });

  document.addEventListener("DOMContentLoaded", function () {
    button().setAttribute("role", "button");
    button().setAttribute("aria-controls", "ask-panel");
    button().setAttribute("aria-expanded", "false");
  });
})();
