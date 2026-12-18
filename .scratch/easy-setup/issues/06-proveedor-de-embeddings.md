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

## Comments

**Implementación (2026-12-18).** Cada criterio con su test, suite en verde (`go test ./...`):

- Opciones preparadas (Ninguno, GitHub Models sobre `openai` con `https://models.github.ai/inference`, OpenAI sobre `openai`, Ollama sobre `ollama`, Otro pide endpoint y modelo) → `tests/webembeddings_test.go`: `TestSettingsOffersThePreparedProviders`, `TestEachOptionAsksOnlyForWhatItNeeds`, `TestSavingEachOptionWritesItsConfiguration`.
- GitHub Models explica el token fine-grained con `models:read`, enlaza a `https://github.com/settings/personal-access-tokens/new` y menciona Copilot Business → `TestGitHubModelsOptionExplainsHowToCreateTheToken`.
- Clave en `credentials.json` (0600, escritura atómica) referenciada por `api_key_ref`; `api_key_env` sigue y tiene prioridad → `tests/credentials_test.go` (`TestSavedCredentialIsSentAsTheProviderKeyAndStaysOutOfTheYAML`, `TestEnvironmentVariableWinsOverTheSavedCredential`, `TestMissingCredentialIsAnErrorThatNamesIt`, `TestReplacingTheSavedCredentialSwitchesTheKeyOnTheNextReconfigure`), `TestSavingGitHubModelsKeepsTheTokenOutOfTheYAMLAndTheResponses`, `TestLeavingTheKeyBlankKeepsTheSavedOne`, `TestEachOptionKeepsItsOwnKey`.
- Ninguna respuesta con la clave completa, solo los últimos 4 caracteres → `TestOnlyTheLastCharactersOfACredentialAreExposed`, `TestSavingGitHubModelsKeepsTheTokenOutOfTheYAMLAndTheResponses`, `TestConnectionTestSaysWhyItFailsWithoutLeakingTheKey`, `TestConnectionTestNeverEchoesTheProviderBodyEvenWithASavedKey`.
- «Probar conexión» y «Listar modelos» por adaptador, ocultos donde no se ofrecen (GitHub Models y Ninguno) → `tests/providerprobe_test.go` y `TestListingModelsIsOfferedOnlyWhereTheProviderCanDoIt`, `TestListModelsFillsTheModelSuggestions`. GitHub Models sugiere sus modelos de embeddings en un `datalist`.
- «Probar conexión» en castellano: funciona, sin conexión, clave rechazada, modelo inexistente → `TestConnectionTestReportsSuccessInSpanish`, `TestConnectionTestSaysWhyItFailsWithoutLeakingTheKey`, `TestTestEmbeddingsExplainsWhyItFails`.
- Guardar aplica con `Reconfigure` y refresca el indicador (`HX-Trigger`) → `TestSavingAProviderAppliesItAndRecalculatesVectors`.
- Tests contra `httptest.Server`, ninguno sale a la red.
- `PRODUCT.md` (configuración, secretos, rutas) y README (Proveedores, GitHub Models) actualizados; `GLOSSARY.md` gana «Credencial» y las opciones preparadas.

**Review**: sí, con `ariadna:code-review` (estándares y spec), porque el ticket toca el manejo de errores (clasificación de fallos del Proveedor) y una invariante (los secretos no salen en ninguna respuesta). Hallazgos y resolución:

- *Spec*: el mensaje de error genérico de la prueba podía repetir el cuerpo de la respuesta, y con él una clave guardada o de entorno → ya no se muestra el texto del error, se registra (`d15fc0f`).
- *Spec*: una sola credencial `embeddings` para todas las opciones: al pasar de GitHub Models a OpenAI se enviaba el token de GitHub → una credencial por opción (`github-models`, `openai`, `openai-compatible`) (`8b3769a`).
- *Spec*: al probar, la clave tecleada ganaba a `api_key_env`; al guardar, al revés → misma prioridad (`dd33853`).
- *Spec*: un 404 por endpoint equivocado en «Otro»/Ollama decía solo «no conoce el modelo» → sugiere revisar la dirección (`131ca3c`).
- *Estándares*: endpoint de GitHub Models duplicado, comentario de `mu` desactualizado, discriminante por nombre de plantilla en `probeForm`, orden no determinista del error → refactor sin cambio de comportamiento (`a0e5417`).
- Descartados: «falta test de prioridad de `api_key_env`» (existe, `TestEnvironmentVariableWinsOverTheSavedCredential`); «GitHub Models no lista modelos» (la spec pide ocultar el control si el adaptador no lo ofrece).

**Para el audit / decisiones menores**:
- Guardar no es transaccional: se escriben la clave y el YAML y luego `Reconfigure`. La web valida antes los mismos requisitos que `embedding.New`, así que un fallo ahí es inesperado (500); mismo patrón que las Fuentes del ticket 05.
- Un 403 por límite de uso se mostraría como «clave rechazada»; un 429 cae en el error genérico.
- `/status` sigue mostrando el último error del Proveedor tal cual (comportamiento previo a este ticket); si un Proveedor repitiera la clave en el cuerpo del error, saldría ahí.
- La pregunta abierta de la spec (límites de GitHub Models con Copilot Business) no se ha verificado en la documentación oficial: el texto dice solo que son más altos.
- Test intermitente previo al ticket: `SQLITE_BUSY` en `Index` mientras la cola de embeddings escribe (≈1/20 ejecuciones ya en `0fa49ae`).
