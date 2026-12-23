# ADR 0006: El Bibliotecario responde con un Proveedor aparte y solo muestra lo que cita

Estado: aceptado.

## Contexto

Sparck encuentra los Documentos que hablan de un tema, pero la respuesta hay que leerla. El Bibliotecario la redacta con un modelo de lenguaje (#42). Eso añade tres riesgos que la búsqueda no tenía: que el texto de los Documentos salga del equipo, que el modelo invente y que lo que escriba (HTML, enlaces, instrucciones coladas en un Documento) acabe actuando en el navegador.

## Decisión

### Qué modelo responde

- El que diga la sección `librarian` del YAML: un solo Proveedor y un solo modelo, aparte de los de `embeddings`, con `none` por defecto. Sparck no trae ni descarga modelos.
- La misma validación, catálogo, prioridad de claves y Causa del fallo que los embeddings (`internal/provider`). Las Credenciales tienen nombres propios.
- En Ollama el modelo recomendado es `granite4.2:3b`: cabe en un equipo de 8 GB y rechazó las preguntas ajenas en la prueba de #42.

### Dónde se ejecuta y qué datos salen

- El modelo se ejecuta donde diga el Proveedor: en el propio equipo con Ollama local; en la máquina de `endpoint` o en OpenAI en otro caso.
- En cada pregunta salen hacia él la pregunta y, como mucho, 4 Fragmentos (su Título, su breadcrumb y su texto). Desde la segunda pregunta de una Conversación salen además, para reescribirla, las 4 últimas preguntas y Respuestas, recortadas; la Conversación viaja desde la página, y sus Respuestas se guardan en el equipo (ADR 0008). Al continuar una guardada, esas preguntas y Respuestas salen hacia el Proveedor vigente, aunque se empezara con otro. No sale nada más de la biblioteca, ni el modelo puede pedirlo: no tiene herramientas ni acceso a archivos.
- Sin Fragmentos no se llama al modelo.
- Si hay Proveedor de embeddings, la pregunta se envía además a ese Proveedor para buscar por significado, como en la búsqueda.

### Por qué no se muestra nada sin Citas

- Un modelo responde con la misma seguridad cuando sabe y cuando inventa. La Cita es lo único comprobable: apunta a un Fragmento que sí se envió y lleva a su sección.
- Sin ninguna Cita válida, o si el modelo dice que no está, se muestra «no lo encuentro» y no su texto. Las referencias a Fragmentos no enviados se quitan.
- Se prefiere callar una respuesta correcta sin citar a enseñar una inventada. Por eso la instrucción recuerda citar justo después de la pregunta: sin ese recordatorio `granite4.2:3b` acertaba sin citar.
- Una Cita válida no garantiza que lo dicho sea correcto; por eso se enseñan los Fragmentos consultados.

### Seguridad del texto

- Los Fragmentos van marcados como datos y la instrucción dice que no se obedezcan.
- La Respuesta se pinta sin HTML crudo, imágenes, enlaces ni diagramas mermaid; los únicos enlaces son las Citas.
- El texto del error del Proveedor va solo al registro.

## Alternativas descartadas

- **Reutilizar el Proveedor de embeddings**: son modelos distintos y alguien puede querer embeber en local y responder fuera, o al revés.
- **Mostrar el texto sin Citas con un aviso**: el aviso no distingue lo inventado de lo leído.

## Consecuencias

- `internal/generation` habla con los Proveedores de generación e `internal/librarian` orquesta recuperar, preguntar y verificar; la fachada compone y delega (ADR 0002).
- Con JavaScript, la Respuesta se ve mientras se escribe (`POST /ask` con `Accept: application/x-ndjson`). Cada actualización pasa por el mismo renderizado y la misma regla de Citas: no sale texto del modelo antes de la primera válida.
- Una respuesta no tiene tiempo máximo total: se da por caído al Proveedor que calla 2 minutos. Parar o cerrar la página cancela la petición.
