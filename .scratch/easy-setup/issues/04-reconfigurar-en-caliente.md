# 04: Reconfigurar en caliente y guardar el YAML

**What to build:** La fachada gana `Reconfigure(ctx, cfg)`: valida la configuración nueva y, si es válida, la aplica sin reiniciar. Además, la configuración se puede guardar en disco de forma atómica. Es lo que usarán los formularios de los tickets 05 y 06.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Configuración inválida → error y no cambia nada.
- [ ] Fuente añadida: sus Documentos aparecen en la búsqueda; Fuente quitada: sus Documentos, Fragmentos, vectores y enlaces desaparecen del índice.
- [ ] Cambio de Proveedor o de modelo de embeddings: la cola usa el nuevo y los vectores del modelo anterior se invalidan; la búsqueda por texto sigue funcionando mientras tanto.
- [ ] El vigilante de cambios (`Watch`) pasa a seguir las Fuentes nuevas y deja las quitadas.
- [ ] `Reconfigure` se serializa con los indexados en curso, igual que `Index`.
- [ ] La orquestación vive en `internal/indexer` (ADR 0002); la fachada solo delega.
- [ ] Guardar la configuración: escritura atómica (temporal + renombrar), crea la carpeta si no existe; volver a cargar el archivo da la misma configuración. Se puede saber si el archivo original tenía comentarios.
- [ ] Tests sobre la fachada para cada caso y sobre el cargador/guardado público con carpetas temporales.
