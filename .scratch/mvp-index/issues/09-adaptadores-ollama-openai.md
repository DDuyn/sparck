# 09: Adaptadores Ollama y OpenAI

**What to build:** El usuario elige en `library.yaml` un Proveedor local (Ollama) o uno OpenAI-compatible (OpenAI, Azure OpenAI, LM Studio, GitHub Models) con su endpoint, modelo y variable de entorno de la clave, y la búsqueda semántica funciona con él.

**Blocked by:** 08

**Status:** ready-for-agent

- [ ] Adaptador `ollama` (endpoint configurable, por defecto local).
- [ ] Adaptador `openai` para APIs compatibles (endpoint configurable).
- [ ] Clave leída de la variable indicada en `api_key_env`; nunca del YAML.
- [ ] Proveedor desconocido o variable de clave vacía cuando es necesaria → error claro al abrir.
- [ ] Errores HTTP del Proveedor se propagan para que la búsqueda degrade a FTS.
- [ ] Tests contra un `httptest.Server` que simula cada API (petición, lotes, errores).
