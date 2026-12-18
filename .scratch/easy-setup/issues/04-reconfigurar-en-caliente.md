# 04: Reconfigurar en caliente y guardar el YAML

**What to build:** La fachada gana `Reconfigure(ctx, cfg)`: valida la configuración nueva y, si es válida, la aplica sin reiniciar. Además, la configuración se puede guardar en disco de forma atómica. Es lo que usarán los formularios de los tickets 05 y 06.

**Blocked by:** 01

**Status:** done

- [x] Configuración inválida → error y no cambia nada.
- [x] Fuente añadida: sus Documentos aparecen en la búsqueda; Fuente quitada: sus Documentos, Fragmentos, vectores y enlaces desaparecen del índice.
- [x] Cambio de Proveedor o de modelo de embeddings: la cola usa el nuevo y los vectores del modelo anterior se invalidan; la búsqueda por texto sigue funcionando mientras tanto.
- [x] El vigilante de cambios (`Watch`) pasa a seguir las Fuentes nuevas y deja las quitadas.
- [x] `Reconfigure` se serializa con los indexados en curso, igual que `Index`.
- [x] La orquestación vive en `internal/indexer` (ADR 0002); la fachada solo delega.
- [x] Guardar la configuración: escritura atómica (temporal + renombrar), crea la carpeta si no existe; volver a cargar el archivo da la misma configuración. Se puede saber si el archivo original tenía comentarios.
- [x] Tests sobre la fachada para cada caso y sobre el cargador/guardado público con carpetas temporales.

## Comments

**Implementación (2026-12-18).** Cada criterio con su test, todos en verde (`go test -race ./...`):

- Configuración inválida → `TestReconfigureRejectsAnInvalidConfigurationAndChangesNothing`.
- Fuente añadida/quitada → `TestReconfigureAddsASourceAndIndexesItsDocuments`, `TestReconfigureRemovingASourceDropsItsDocumentsChunksAndLinks` (el borrado de Fragmentos, vectores y enlaces va por `ON DELETE CASCADE`).
- Cambio de Proveedor o modelo → `TestReconfigureChangingTheModelInvalidatesOldVectorsAndKeepsTextSearchWorking`, `TestReconfigureCanSwitchSemanticSearchOff`.
- `Watch` sigue las Fuentes nuevas → `TestReconfigureMakesWatchFollowNewSourcesAndLeaveRemovedOnes`.
- Serialización con `Index` → `TestReconfigureIsSerializedWithRunningIndexes`.
- Orquestación en `internal/indexer` → `Indexer.Reconfigure` (Fuentes, clasificador, indexado) e `indexer.Embeddings` (cambio de cola); la fachada valida, decide si cambió el Proveedor y delega.
- Guardado atómico y comentarios → `tests/configsave_test.go` (`library.SaveConfig`, `library.ConfigHasComments`).

**Review** (`ariadna:code-review`, obligatoria: el ticket toca el manejo de errores de `Reconfigure` y la invariante «inválida → no cambia nada»). Hallazgos arreglados en commits propios:

- La fachada orquestaba el cambio de cola de embeddings y escribía en `store` (ADR 0002) → se movió a `indexer.Embeddings`; `Searcher.SetEmbedder`.
- Se ignoraba el error al descartar los vectores al pasar a `none` → `Reconfigure` lo devuelve.
- Carrera entre `Watch` y `Reconfigure` (un vigilante nuevo podía quedarse con las Fuentes viejas) y vigilantes parados que nunca se olvidaban → arreglado bajo `watchMu`; sin test determinista posible (ventana muy estrecha).
- `SaveConfig` pisaba los permisos del archivo anterior → los conserva (test).

Aceptados sin cambio, documentados en el comentario de `Reconfigure`:

- Si la configuración ya se aplicó pero falla vigilar las Fuentes nuevas, devuelve el informe y el error.
- `SaveConfig` guarda las rutas tal como vienen: absolutas si salen de `LoadConfig`. El archivo sigue siendo válido.
- Entre aplicar la configuración y cambiar el Proveedor hay un intervalo breve en el que `Status` puede mostrar el modelo anterior.
- Lo hecho sin pedirlo: `Reconfigure` acepta `WithEmbedder`, para inyectar un Proveedor en los tests, como `Open`. Además, se añadió `omitempty` a `classify`, `endpoint`, `model` y `api_key_env`, para que el archivo guardado se vuelva a cargar igual.
