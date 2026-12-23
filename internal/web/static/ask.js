// Preguntar: envía la pregunta sin recargar y pinta la Respuesta mientras el
// modelo la escribe. Sin JavaScript el formulario se envía entero, como siempre.
(function () {
  "use strict";
  if (!window.fetch || !window.AbortController || !window.TextDecoder || !window.TextEncoder) return;

  var STREAM = "application/x-ndjson";
  var current = null; // la pregunta en curso

  // El Personaje cuenta cómo va la pregunta: traduce el desenlace que marca el
  // servidor a un estado de app.css (vacío: reposo).
  var OUTCOME_STATES = { found: "found", none: "none", failed: "none", interrupted: "" };
  var resting = null; // la vuelta a reposo pendiente
  var held = false; // hay un desenlace que espera a que se abra el panel

  function show(state) {
    clearTimeout(resting);
    held = false;
    delete document.documentElement.dataset.librarianHeld;
    if (state) document.documentElement.dataset.librarian = state;
    else delete document.documentElement.dataset.librarian;
  }

  // settle deja un desenlace un rato o, con el panel cerrado, hasta abrirlo.
  function settle(ask, state) {
    show(state);
    if (!state) return;
    var panel = ask.form.closest("#ask-panel");
    if (panel && panel.hidden) {
      held = true;
      document.documentElement.dataset.librarianHeld = "";
    } else resting = setTimeout(show, 4000);
  }

  document.addEventListener("sparck:panel-open", function () {
    if (held) show("");
  });

  // turnSection abre el sitio de una pregunta al final de la Conversación. Hasta que el
  // servidor contesta, ya la muestra y la lleva como interrumpida.
  function turnSection(form, output, question) {
    var el = document.createElement("section");
    el.className = "ask-result";
    el.setAttribute("aria-label", "Respuesta");
    var heading = document.createElement("h2");
    heading.className = "ask-question";
    heading.textContent = question;
    var turn = document.createElement("input");
    turn.type = "hidden";
    turn.name = "turn";
    turn.setAttribute("form", form.id);
    var bytes = new TextEncoder().encode(JSON.stringify({ q: question, stopped: true }));
    turn.setAttribute("value", btoa(Array.from(bytes, function (b) { return String.fromCharCode(b); }).join("")));
    el.append(heading, turn);
    output.appendChild(el);
    return el;
  }

  // El HTML es del servidor, que ya lo ha limpiado; htmx y el resaltado tienen
  // que enterarse de que ha llegado.
  function paint(ask, update) {
    ask.notice.innerHTML = update.notice;
    var el = ask.section;
    el.innerHTML = update.result;
    // El servidor lo asocia al formulario de la página; puede ser el del panel.
    el.querySelector("[name=turn]").setAttribute("form", ask.form.id);
    if (window.htmx) window.htmx.process(el);
    el.dispatchEvent(new CustomEvent("sparck:content", { bubbles: true }));
    if (!update.done && el.querySelector(".answer")) ask.status.textContent = "Escribiendo la respuesta…";
  }

  // keep deja la Conversación guardada en el formulario, para la siguiente pregunta.
  // La página, además, toma su dirección sin recargar; en el panel, a ella lleva
  // «Abrir en la página».
  function keep(ask, number) {
    ask.form.elements.conversation.value = number;
    // El estado es el de htmx: sin él, ir atrás no restauraría la página.
    if (ask.form.closest("#page")) {
      history.replaceState(history.state, "", "/ask/" + number);
      offerDeletion(ask.form.closest("#page"), number);
    } else document.querySelector("#ask-panel .ask-expand").setAttribute("href", "/ask/" + number);
  }

  // offerDeletion deja borrar desde la cabecera la conversación recién guardada. htmx
  // fija el destino de un formulario al verlo por primera vez: se pone uno nuevo.
  function offerDeletion(page, number) {
    var old = page.querySelector(".conversation-delete");
    if (old.dataset.conversation === String(number)) return;
    var control = old.cloneNode(true);
    var form = control.querySelector("form");
    control.dataset.conversation = form.dataset.conversation = number;
    form.setAttribute("action", "/ask/" + number + "/delete");
    control.hidden = false;
    control.open = false;
    old.replaceWith(control);
    if (window.htmx) window.htmx.process(control);
  }

  // Las instantáneas que htmx guarda para ir atrás llevan el texto de lo borrado,
  // también la de la página desde la que se borra: tras borrar, no queda ninguna.
  var deleted = false;
  document.addEventListener("htmx:beforeSwap", function (e) {
    var from = e.detail.requestConfig.elt;
    // Otro intercambio entre medias (el del estado) no la olvida.
    if (from.classList.contains("delete-form") && e.detail.xhr.status === 200) deleted = true;
  });
  document.addEventListener("htmx:afterSettle", function () {
    if (!deleted) return;
    deleted = false;
    localStorage.removeItem("htmx-history-cache");
  });

  // Sin instantánea, ir atrás pide la página; si la conversación ya no está, htmx no
  // pinta el 404: se carga entera.
  document.addEventListener("htmx:historyCacheMissLoadError", function (e) {
    if (/^\/ask\/\d+/.test(e.detail.path)) location.reload();
  });

  // htmx no se entera de ese cambio de dirección y guardaría la instantánea bajo la
  // anterior. La suya la dice el formulario que se guarda: al ir atrás, la barra
  // de direcciones ya es la de otra página. Sobra la que hubiera de esa dirección.
  document.addEventListener("htmx:historyItemCreated", function (e) {
    var item = e.detail.item;
    var field = document.querySelector("#page .ask-form [name=conversation]");
    if (!field || !field.value || !/^\/ask(\/\d+)?(\?|$)/.test(item.url)) return;
    item.url = "/ask/" + field.value;
    var cache = e.detail.cache;
    for (var i = cache.length - 1; i >= 0; i--) {
      if (cache[i].url === item.url) cache.splice(i, 1);
    }
  });

  // showOpenConversation deja ver que hay una conversación abierta en la página: la lista
  // se va y la cabecera ofrece salir de ella. La del panel la ofrece siempre.
  function showOpenConversation(form) {
    var page = form.closest("#page");
    if (!page) return;
    var list = page.querySelector("#conversations");
    if (list) list.remove();
    page.querySelector(".ask-nav").hidden = false;
  }

  // finish deja el formulario listo para otra pregunta. note, si lo hay, queda
  // bajo lo escrito.
  function finish(ask, state, message, note) {
    if (current !== ask) return;
    current = null;
    settle(ask, state);
    ask.form.classList.remove("asking");
    ask.button.disabled = false;
    if (document.activeElement === ask.stop) ask.button.focus();
    ask.stop.hidden = true;
    ask.status.textContent = message;
    // Parada o fallida, la pregunta vuelve a la caja para corregirla, salvo que
    // ya se esté escribiendo otra.
    if ((note || ask.section.querySelector("[role=alert]")) && !ask.field.value) ask.field.value = ask.question;
    if (note) {
      var p = document.createElement("p");
      p.className = "notice notice-warn ask-note";
      p.textContent = note;
      ask.section.appendChild(p);
    }
  }

  // stop abandona la pregunta en curso: al abortar, el servidor cancela también
  // la petición al Proveedor.
  function stop() {
    var ask = current;
    if (!ask) return;
    ask.abort.abort();
    finish(ask, "", "Respuesta interrumpida.", "Respuesta interrumpida.");
  }

  // La instantánea del historial de htmx es HTML: lo escrito y elegido en el
  // formulario tiene que estar en él para volver a verlo junto a su Respuesta.
  function keepFields() {
    var form = document.querySelector("#page .ask-form");
    if (!form) return;
    var question = form.elements.question;
    question.textContent = question.value;
    var source = form.elements.source;
    if (!source) return;
    Array.prototype.forEach.call(source.options, function (o) {
      o.toggleAttribute("selected", o.selected);
    });
  }

  function read(ask, response) {
    var reader = response.body.getReader();
    var decoder = new TextDecoder();
    var pending = "";
    function next() {
      return reader.read().then(function (chunk) {
        if (current !== ask) return;
        if (chunk.done) throw new Error("the stream ended early");
        pending += decoder.decode(chunk.value, { stream: true });
        var lines = pending.split("\n");
        pending = lines.pop();
        for (var i = 0; i < lines.length; i++) {
          var update = JSON.parse(lines[i]);
          paint(ask, update);
          ask.painted = true;
          if (update.conversation) keep(ask, update.conversation);
          if (update.done) {
            var failed = ask.section.querySelector("[role=alert]");
            var mark = ask.section.querySelector("[data-outcome]");
            var state = mark ? OUTCOME_STATES[mark.dataset.outcome] : "";
            return finish(ask, state, failed ? "La respuesta ha fallado." : "Respuesta terminada.");
          }
        }
        return next();
      });
    }
    return next();
  }

  document.addEventListener("submit", function (e) {
    var form = e.target;
    if (!form.classList || !form.classList.contains("ask-form")) return;
    e.preventDefault();
    if (current && current.form === form) return;
    stop(); // la del panel, si se pregunta en la página, o al revés
    var page = form.parentElement;
    var ask = current = {
      form: form,
      button: form.querySelector("button[type=submit]"),
      stop: form.querySelector(".ask-stop"),
      status: form.querySelector(".ask-status"),
      notice: page.querySelector(".ask-notice"),
      output: page.querySelector(".ask-output"),
      abort: new AbortController(),
    };
    var body = new URLSearchParams(new FormData(form));
    var field = form.elements.question;
    var question = field.value;
    ask.field = field;
    ask.question = question;
    ask.section = turnSection(form, ask.output, question.trim());
    field.value = "";
    showOpenConversation(form);
    form.classList.add("asking");
    ask.button.disabled = true;
    ask.stop.hidden = false;
    show("searching");
    ask.status.textContent = "Buscando en tus Documentos y esperando al modelo…";

    fetch(form.action, { method: "POST", headers: { Accept: STREAM }, body: body, signal: ask.abort.signal })
      .then(function (response) {
        if (current !== ask) return;
        // Sin flujo (ya no hay Proveedor, o la pregunta está en blanco): que la
        // pinte el servidor entera.
        if (response.ok && response.headers.get("Content-Type") !== STREAM) {
          ask.section.remove();
          field.value = question;
          return form.submit();
        }
        if (!response.ok) throw new Error("HTTP " + response.status);
        return read(ask, response);
      })
      .catch(function (err) {
        if (current !== ask) return; // parada a propósito
        console.error("ask:", err);
        ask.abort.abort();
        // Si no llegó nada del servidor, la pregunta no entra en la Conversación.
        if (!ask.painted) ask.section.querySelector("[name=turn]").remove();
        finish(ask, "none", "La respuesta ha fallado.", "No se pudo completar la respuesta. Comprueba que Sparck sigue en marcha y vuelve a preguntar.");
      });
  });

  // Intro envía la pregunta y Mayús+Intro cambia de línea. El Intro que acaba una
  // composición (IME) es del teclado, no del formulario.
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
    var field = e.target;
    if (!field.matches || !field.matches(".ask-form [name=question]")) return;
    e.preventDefault();
    if (field.value.trim()) field.form.requestSubmit();
  });

  document.addEventListener("click", function (e) {
    if (e.target.closest && e.target.closest(".ask-stop")) stop();
  });

  // Ir a otra página de la aplicación también abandona la pregunta (cerrar la
  // pestaña ya la aborta el navegador), antes de que htmx guarde la instantánea.
  // La del panel sigue: no se va con la página.
  function leavePage() {
    if (current && current.form.closest("#page")) stop();
  }
  document.addEventListener("htmx:beforeHistorySave", function () {
    leavePage();
    keepFields();
  });
  document.addEventListener("htmx:beforeSwap", function (e) {
    if (e.detail.target && e.detail.target.id === "page") leavePage();
  });
})();
