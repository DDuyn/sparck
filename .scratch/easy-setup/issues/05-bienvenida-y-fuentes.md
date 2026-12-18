# 05: Bienvenida y gestión de Fuentes desde la interfaz

**What to build:** Sin Fuentes, `/` lleva a `/welcome`, que pide la carpeta del proyecto. En `/settings` se ven, añaden, editan y quitan Fuentes. Al guardar se escribe el YAML y se aplica con `Reconfigure`, sin reiniciar.

**Blocked by:** 03, 04

**Status:** done

- [x] `/` redirige a `/welcome` si no hay Fuentes; con Fuentes, la bienvenida no estorba.
- [x] Al escribir o pegar una ruta (htmx), se indica si existe, si es una carpeta y cuántos `.md` encontraría con los `include`/`exclude` actuales.
- [x] El nombre se propone a partir del nombre de la carpeta y se puede cambiar.
- [x] Editar `include`/`exclude` y quitar Fuentes.
- [x] Errores de validación en castellano junto al campo que falla (ruta inexistente, nombre repetido, nombre con `/`).
- [x] Tras guardar se ve el progreso del indexado en el indicador de estado.
- [x] `/settings` muestra la ruta del archivo de configuración en uso y avisa si guardar va a perder comentarios.
- [x] Enlace a `/settings` visible en la interfaz.
- [x] Tests HTTP: redirección a bienvenida, validación de ruta con recuento, guardar y ver Documentos nuevos en la búsqueda, errores por campo, página completa vs parcial según `HX-Request`.
- [x] `PRODUCT.md` (rutas web) y README (primer arranque) actualizados.

## Comments

**Implementación (2026-12-18).** Cada criterio con su test, suite en verde (`go test -race ./...`), todo en `tests/websettings_test.go` salvo lo indicado:

- `/` → `/welcome` sin Fuentes; con Fuentes no estorba → `TestHomeWithoutSourcesRedirectsToWelcome`, `TestHomeWithSourcesIsNotRedirectedAndWelcomeStepsAside`.
- Validación de ruta con recuento (existe, carpeta, `.md` con `include`/`exclude`) → `TestPreviewTellsWhetherThePathExistsAndHowManyMarkdownFiles` y, en la fachada, `PreviewSource` (`tests/sourcepreview_test.go`).
- Nombre propuesto desde la carpeta (swap fuera de banda, solo si el nombre está vacío) → `TestPreviewSuggestsTheNameFromTheFolderOnlyWhenTheNameIsEmpty`, `TestWelcomeSavesTheFirstSourceAndItsDocumentsAreSearchable`.
- Editar `include`/`exclude`, añadir y quitar → `TestSettingsAddsEditsAndRemovesSources`, `TestSettingsAddActionOnlyAddsABlankRowWithoutSaving`.
- Errores en castellano junto al campo → `TestSettingsErrorsAppearNextToTheFieldThatFails`, `TestWelcomeShowsFieldErrorsInSpanishAndSavesNothing`. La validación devuelve ahora `*FieldError` (fuente, campo, código) en vez de solo texto (`TestReconfigureErrorsCarryTheFailingSourceAndField`).
- Progreso tras guardar: la respuesta lleva `HX-Trigger: sparck:refresh-status` y el indicador de estado lo escucha. **Matiz**: `Reconfigure` indexa de forma síncrona, así que el POST vuelve cuando el texto ya está indexado; lo que se ve avanzar en el indicador son los embeddings pendientes.
- Archivo en uso y aviso de comentarios → `TestSettingsListsSourcesTheConfigFileAndTheCommentWarning`. Enlace «Ajustes» en la barra → `TestEveryPageLinksToSettings`.
- Página completa vs parcial → `TestWelcomeIsAFullPageOrAFragmentDependingOnHtmx`, `TestSettingsIsAFullPageOrAFragmentDependingOnHtmx`. POST con `Origin` ajeno → 403 (`TestSettingsPostsAreProtectedAgainstForeignOrigins`).
- La CLI pasa el archivo resuelto a la web: `TestServeSavesSettingsIntoTheResolvedConfigFile`.
- `PRODUCT.md` (rutas web) y README (primer arranque) actualizados.

**Review**: no la hice con `ariadna:code-review`. El ticket no toca el manejo de errores de `Reconfigure` ni una invariante del dominio (solo lo consume: la validación sigue siendo la de `config.Validate`, con el tipo de error enriquecido), y cada comportamiento tiene su test. Queda para el audit de la feature.

**Para el audit / decisiones menores**: la validación muestra un solo error por envío (el primero que detecta `Validate`); la bienvenida con Fuentes ya existentes añade en vez de reemplazar; sin `WithConfigFile` los cambios se aplican pero no se escriben.
