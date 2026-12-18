# Backlog

Ideas pendientes tras el MVP (`.scratch/mvp-index/`), en orden de prioridad. Cada una se convierte en una feature con su `spec.md` y sus tickets en `.scratch/<feature>/` cuando le toque.

## 1. Uso sin conocimientos técnicos — `.scratch/easy-setup/`

Que un compañero sin Go ni terminal pueda usar Sparck. Opción elegida: **aplicación de doble clic** (no una versión web pura en GitHub Pages: obligaría a reescribir indexado y búsqueda para el navegador y solo funcionaría en Chrome/Edge).

- Binarios para Linux, macOS y Windows publicados en una GitHub Release al crear un tag.
- Arranca sin `sparck.yaml`: valores por defecto y configuración en una carpeta por usuario (`~/.config/sparck/`, `%AppData%\sparck`); `-config` sigue disponible.
- `sparck serve` abre el navegador solo (`-no-open` para evitarlo).
- Pantalla de bienvenida y configuración de las Fuentes desde la interfaz (ruta escrita o pegada, validada al momento con el recuento de `.md`); al guardar se reescribe el YAML y se reindexa sin reiniciar.
- Configuración del Proveedor de embeddings desde la interfaz: `none`/`ollama`/`openai`, modelo, endpoint y variable de la clave; botón para probar la conexión y, con Ollama, lista de modelos instalados. Al cambiar de modelo se recalculan los vectores.
- Requiere un ADR y cambiar `PRODUCT.md`: la configuración deja de editarse solo a mano.
- Antes de publicar: renombrar el repo a `sparck` para que coincida con el módulo Go.

## 2. Configurar el modelo de chat desde la interfaz

Parte de "configurar el uso": el Proveedor y el modelo de chat de la bibliotecaria, ya preparado aunque la bibliotecaria aún no exista. Reutiliza la pantalla de embeddings de la 1 (probar conexión, listar modelos de Ollama). Depende de la 1.

## 3. Investigación de lectores de Markdown

Comparar MkDocs Material, Docusaurus, VitePress, Obsidian y GitHub, y dejar una lista de candidatas en `docs/`: callouts, front matter, listas de tareas, notas al pie, KaTeX, copiar código, ampliar imágenes, enlaces `[[wiki]]`… Se puede hacer en paralelo con la 1.

## 4. Lector y diseño de la app

Aplicar las mejoras elegidas en la 3 y rediseñar la interfaz, juntas porque tocan las mismas pantallas.

## 5. Bibliotecaria (Iteración 2 de `docs/PLAN.md`)

Chat RAG: ante "en Sparck, ¿cómo funcionan los embeddings?" recupera Fragmentos con la búsqueda híbrida (filtrable por Fuente), responde solo con ellos citando `archivo › sección` con enlaces al lector, y muestra la respuesta mientras se genera (SSE). Límites: solo explica lo escrito en los `.md` y lo que el buscador recupere. Depende de la 2.
