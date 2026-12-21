# Sparck

Biblioteca local de documentación Markdown con búsqueda híbrida (texto + semántica). Go + SQLite + htmx. Ver `docs/PLAN.md` y, para la arquitectura y los patrones, `docs/ARCHITECTURE.md`.

## Forma de trabajo

- **TDD obligatorio** (skill `ariadna:tdd`): red → green → refactor. Ningún código de producción sin un test que falle primero.
- Flujo: el de Ariadna (bloque de abajo). Features y tickets son issues de GitHub; `.scratch/` guarda solo el histórico de `mvp-index` y `easy-setup`.
- Tests con `go test ./...`; fixtures markdown en `tests/testdata/`. Tests solo en las costuras acordadas: la fachada `library` y HTTP (`httptest`). Excepción: tests de tabla directos en los paquetes puros `mdparse`, `classify` y `search`, y en `folderpicker` (con un ejecutor de comandos falso).
- Organización de tests: los tests de la fachada (y, más adelante, los HTTP) viven en la carpeta `tests/`, no sueltos en la raíz; los tests de tabla de los paquetes puros van junto a su paquete (`internal/mdparse/`…). Un archivo `<funcionalidad>_test.go` por área (`config`, `index`, `search`, `classify`, `chunks`…), nunca un único archivo grande. Los helpers compartidos viven en `testhelpers_test.go`. Un ticket nuevo añade su propio archivo.
- Arquitectura (módulos profundos, SQL solo en `internal/store` con `.sql` embebido, reglas de dependencia): ver `docs/adr/0001-arquitectura-modulos-profundos.md` `docs/adr/0002-orquestacion-en-indexer-y-retrieval.md` (la fachada solo compone y delega; la orquestación vive en `internal/indexer` y `internal/retrieval`) y `docs/adr/0003-aplicacion-no-libreria.md` (es una aplicación: la fachada vive en `internal/library` y el módulo no exporta paquetes).
- Idioma: el código va en inglés (identificadores, errores, nombres y mensajes de tests); los comentarios de documentación pueden ir en castellano; la UI, la salida de la CLI y los documentos para personas, en castellano. Vocabulario del dominio y su traducción en `GLOSSARY.md`.

<!-- ariadna:inicio -->
## Producto (Ariadna)
Lee `PRODUCT.md` antes de cualquier grilling, spec o ticket: es la verdad actual del producto, y cada decisión vale hasta que una story la cambie.
- **Rail**: una idea de un sistema que no está en curso se aparca en «Niebla». Si el sistema en curso la necesita, se registra como sustituto con su contrato. Pregunta de vuelta: «¿qué necesita el sistema actual de esto hoy?».
- **Sustituto**: es provisional y se tira cuando llega el sistema real. El **contrato** que asume es firme: cambiarlo es una story. El trabajo pendiente para un sistema que aún no tiene feature va a «Sustitutos».
- El grilling de feature toca `PRODUCT.md` solo si cambia un sustituto o una decisión. Cuando termina un `/ariadna:wayfinder`, vuelca ahí sus decisiones.
- **Cierre de feature**: la cierra `retro`, no su último ticket.

## Flujo (Ariadna)
- **`feature`, `wayfinder` y `ticket` las lanza el usuario**: al terminar un grilling, propón la siguiente (`/ariadna:feature`…) y para.
- **Implementar es TDD.** «Implementa», «arregla», «ticket N» o «añade»: el código de producción se escribe con la skill `ariadna:tdd`. Algo roto o lento: `ariadna:diagnosing-bugs` antes de proponer arreglo.
- **Trunk-based**: se commitea directamente en `main`, que es la rama de integración: cada ticket entra en cuanto termina (rebase, tests verdes, fast-forward). El `push` lo hace el usuario a mano; en modo autónomo lo hacen sus sesiones y lo controla el hook `push-guard`.
- **La review del ticket la decide la sesión**: si la hace, en los dos ejes (estándares y spec) y una sola vez; sus arreglos van en commits propios, con TDD, y no pasan otra review. Es obligatoria si el ticket toca el manejo de errores o una invariante del dominio, aunque el cambio sea pequeño. Deja siempre en el comentario del ticket si la hizo y por qué (o por qué no). El diseño de la feature entera lo revisa el audit que lanza `retro`.
- **Cerrar un ticket es parte de implementarlo**: al integrarlo con tests verdes, marca sus criterios y ciérralo con `Closes #<n>` en su commit. El trabajo pendiente que dependa de otra feature va como requisito al cuerpo de esa feature.
- **Un ticket se hace con `/ariadna:ticket <n>`**, mejor en una sesión limpia: lo hace de principio a fin con Sonnet. El resto del trabajo va con el modelo de la sesión.
<!-- ariadna:fin -->
