# 09: Adaptadores Ollama y OpenAI

**What to build:** El usuario elige en `library.yaml` un Proveedor local (Ollama) o uno OpenAI-compatible (OpenAI, Azure OpenAI, LM Studio, GitHub Models) con su endpoint, modelo y variable de entorno de la clave, y la búsqueda semántica funciona con él.

**Blocked by:** 08

**Status:** done

- [x] Adaptador `ollama` (endpoint configurable, por defecto local).
- [x] Adaptador `openai` para APIs compatibles (endpoint configurable).
- [x] Clave leída de la variable indicada en `api_key_env`; nunca del YAML.
- [x] Proveedor desconocido o variable de clave vacía cuando es necesaria → error claro al abrir.
- [x] Errores HTTP del Proveedor se propagan para que la búsqueda degrade a FTS.
- [x] Tests contra un `httptest.Server` que simula cada API (petición, lotes, errores).
