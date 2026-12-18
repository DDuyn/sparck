# 06: Configurar el Proveedor de embeddings desde la interfaz

**What to build:** En `/settings`, una sección para elegir el Proveedor de embeddings entre opciones preparadas: Ninguno, GitHub Models, OpenAI, Ollama y Otro compatible con OpenAI. Cada opción rellena el endpoint y pide solo lo necesario. Se puede probar la conexión y elegir el modelo de una lista. Las claves se guardan fuera del YAML. GitHub Models es la opción para quien tiene Copilot.

**Blocked by:** 05

**Status:** done

- [x] Opciones preparadas: GitHub Models (`https://models.github.ai/inference`) y OpenAI sobre el adaptador `openai`; Ollama sobre `ollama`; Otro pide endpoint y modelo.
- [x] La opción GitHub Models explica cómo crear un token fine-grained con `models:read`, con enlace directo a la página de GitHub, y menciona que con Copilot Business los límites son más altos.
- [x] Clave pegada en la interfaz → se guarda en `credentials.json` en la carpeta de usuario con permisos `0600` y el YAML la referencia por nombre (`api_key_ref`). `api_key_env` sigue funcionando y tiene prioridad.
- [x] Ninguna respuesta HTTP contiene una clave completa: solo se muestran sus últimos caracteres.
- [x] Los adaptadores pueden ofrecer «probar conexión» y «listar modelos» (Ollama: modelos instalados; compatibles con OpenAI: `/models` si existe). Si no lo ofrecen, la interfaz oculta el control.
- [x] «Probar conexión» embebe un texto corto y dice si funciona o por qué no (sin conexión, clave inválida, modelo inexistente), en castellano.
- [x] Al guardar se aplica con `Reconfigure` y el indicador de estado muestra el recálculo de vectores.
- [x] Tests HTTP y de adaptadores contra `httptest.Server`: guardar cada opción, clave guardada fuera del YAML y nunca devuelta, prueba de conexión correcta y fallida, listado de modelos.
- [x] `PRODUCT.md` (configuración, secretos) y README (Proveedores) actualizados.
