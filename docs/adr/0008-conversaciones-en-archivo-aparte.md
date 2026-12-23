# ADR 0008: Las conversaciones se guardan en un archivo aparte del índice

Estado: aceptado.

## Contexto

Lo que contesta el Bibliotecario se perdía al recargar la página o cerrar Sparck (#66). Guardarlo crea los primeros datos de la biblioteca que no salen de las Fuentes: el índice se puede borrar y rehacer entero a partir de ellas; una conversación, no. Además es texto de la persona: lo que ha querido saber.

## Decisión

### Un archivo propio

- `conversations.db`, SQLite, en la carpeta del índice, con su propia numeración de migraciones y, fuera de Windows, permisos `0600`. `internal/store` sigue siendo el único paquete con SQL.
- Va aparte porque borrar el índice es la forma de rehacerlo, y no puede llevarse las conversaciones. Así cada archivo cambia de esquema a su ritmo y con sus permisos.
- El número de una conversación no se reutiliza: su dirección, `/ask/<número>`, no puede pasar a enseñar otra.

### Qué se guarda

- Solo las preguntas con una Respuesta terminada: la pregunta como se escribió, el texto de la Respuesta, la fecha y, de cada Fragmento consultado, lo necesario para nombrarlo y enlazarlo, sin su texto.
- Lo decide `internal/librarian`: guarda lo que acaba de contestar. Las preguntas anteriores que envía el navegador solo sirven para entender la siguiente; nunca llegan al archivo.

### Qué no se guarda

- «No lo encuentro», una pregunta ajena, una fallida (tampoco con la Respuesta a medias) ni una parada. No hay Respuesta que volver a leer.
- El texto de los Fragmentos: es de los Documentos, que pueden cambiar o desaparecer.
- Nada de la conversación va al registro.

### Borrar

- Lo borrado desaparece también del disco: tras cada borrado, `VACUUM` rehace el archivo solo con lo que queda y un checkpoint vacía el `-wal`. El archivo es pequeño y borrar es raro, así que se prefiere a `secure_delete`, que no limpia el `-wal`.

## Alternativas descartadas

- **Tablas en el índice**: borrar el índice borraría las conversaciones.
- **Guardar en el navegador**: se perderían al limpiarlo y no funcionaría sin JavaScript.

## Consecuencias

- Si el archivo no se puede abrir o escribir, Sparck busca y responde igual, la web lo avisa y el detalle va al registro. Al abrirlo se comprueba su integridad (`quick_check`): uno dañado se trata como uno que no se puede abrir, para que la limpieza (`VACUUM`) no lo rehaga.
- Al continuar una conversación, sus últimas preguntas y Respuestas se envían al Proveedor vigente, aunque se empezara con otro (ADR 0006).
