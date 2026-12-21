# Backlog

Ideas pendientes tras el MVP (`.scratch/mvp-index/`), en orden de prioridad. Cada una se convierte en una feature (issue de GitHub con sus tickets como sub-issues, flujo de Ariadna) cuando le toque.

## 1. Uso sin conocimientos técnicos — `.scratch/easy-setup/`

Que un compañero sin Go ni terminal pueda usar Sparck. Opción elegida: **aplicación de doble clic** (no una versión web pura en GitHub Pages: obligaría a reescribir indexado y búsqueda para el navegador y solo funcionaría en Chrome/Edge).

- Binarios para Linux, macOS y Windows publicados en una GitHub Release al crear un tag.
- Arranca sin `sparck.yaml`: valores por defecto y configuración en una carpeta por usuario (`~/.config/sparck/`, `%AppData%\sparck`); `-config` sigue disponible.
- `sparck serve` abre el navegador solo (`-no-open` para evitarlo).
- Pantalla de bienvenida y configuración de las Fuentes desde la interfaz (ruta escrita o pegada, validada al momento con el recuento de `.md`); al guardar se reescribe el YAML y se reindexa sin reiniciar.
- Configuración del Proveedor de embeddings desde la interfaz, eligiendo entre opciones preparadas que rellenan el endpoint y piden solo lo necesario; botón para probar la conexión y lista de modelos disponibles. Al cambiar de modelo se recalculan los vectores. Opciones:
  - **GitHub Models**: API oficial `https://models.github.ai/inference`, compatible con OpenAI; token personal con `models:read`. Gratis con límites en cualquier cuenta, más altos con Copilot Business: es la vía para los embeddings de quien tiene Copilot. (No se usa la API interna de la suscripción de Copilot: no está documentada para terceros.)
  - **OpenAI**, **Ollama** y **Otro compatible con OpenAI** (lo que ya existe).
- Embeddings y chat se configuran por separado: no todos los Proveedores ofrecen los dos.
- Requiere un ADR y cambiar `PRODUCT.md`: la configuración deja de editarse solo a mano.

## 1b. Endurecer easy-setup — issue #2 en GitHub

Hallazgos de la retro de `easy-setup`: guardar sin dejar un YAML roto, `/status` sin secretos, arquitectura del cambio en caliente, documentación, test intermitente y la regla de review. Va antes de la 2: la 2 reutiliza la misma pantalla de Ajustes.

## 1c. Primer uso sin ayuda: asistente y diseño (prioridad sobre la 2)

Lo que se vio al usarla (2026-12-21): funciona, pero solo para quien ya sabe. Un compañero sin conocimientos técnicos no pasa de los Ajustes. Va después de #3 y #4 (tocan la misma pantalla) y se abre como etapa con `/ariadna:product`.

- **Elegir carpeta con el explorador del sistema**: hoy hay que pegar la ruta. El navegador no da rutas reales, así que lo abre el servidor: `osascript` (macOS), el diálogo de carpetas de PowerShell (Windows) y `zenity` (Linux), sin cgo. Respaldo: un explorador de carpetas dentro de la web.
- **Asistente para el Proveedor de embeddings** (lo único que hay que configurar hoy; el chat aún no existe): la búsqueda semántica se presenta como opcional y explicada en una frase, con una opción recomendada y pasos guiados. Ollama: detectar si está en marcha, enlazar la descarga, dar el comando para bajar el modelo, «Comprobar» y modelo elegido solo. GitHub Models: enlace al token con el permiso, pegar y listo.
- **Diseño**: una dirección visual (tipografía, iconos, color) aplicada a bienvenida, Ajustes y el resto. Antes, un prototipo desechable (`ariadna:prototype` + diseño de front) con dos o tres direcciones para elegir. Absorbe la parte de diseño de la 4.

## 2. Configurar el modelo de chat desde la interfaz

Parte de "configurar el uso": el Proveedor y el modelo de chat de la bibliotecaria, ya preparado aunque la bibliotecaria aún no exista. Reutiliza la pantalla de la 1 (opciones preparadas, probar conexión, listar modelos) y añade **GitHub Copilot** mediante el **Copilot SDK** oficial (el usuario inicia sesión con GitHub y se usa su suscripción; gasta *premium requests*; comprobar que hay SDK para Go) y **OpenCode Go**: suscripción con API compatible con OpenAI, solo chat (sin embeddings documentados). Sus modelos gratuitos de Zen solo se pueden usar desde el propio OpenCode. Depende de la 1.

## 3. Investigación de lectores de Markdown

Comparar MkDocs Material, Docusaurus, VitePress, Obsidian y GitHub, y dejar una lista de candidatas en `docs/`: callouts, front matter, listas de tareas, notas al pie, KaTeX, copiar código, ampliar imágenes, enlaces `[[wiki]]`… Se puede hacer en paralelo con la 1.

## 4. Lector y diseño de la app

Aplicar las mejoras elegidas en la 3 y rediseñar la interfaz, juntas porque tocan las mismas pantallas.

## 5. Bibliotecaria (Iteración 2 de `docs/PLAN.md`)

Chat RAG: ante "en Sparck, ¿cómo funcionan los embeddings?" recupera Fragmentos con la búsqueda híbrida (filtrable por Fuente), responde solo con ellos citando `archivo › sección` con enlaces al lector, y muestra la respuesta mientras se genera (SSE). Límites: solo explica lo escrito en los `.md` y lo que el buscador recupere. Depende de la 2.

## Aparcado: distribución

- Firmar el binario (quita SmartScreen en Windows y el aviso de macOS): descartado por ahora, es de pago.
- Cómo se sirve la app (winget/Homebrew, icono en la bandeja en vez de una terminal abierta…): sin decidir. Hoy, la GitHub Release y los avisos del README.
