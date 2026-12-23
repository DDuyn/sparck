# Sparck

Biblioteca local para tu documentación Markdown, con búsqueda híbrida: texto completo más búsqueda semántica opcional. Es un único binario Go con SQLite y htmx, sin servicios que levantar.

- Lector con árbol de navegación, tablas, código resaltado, diagramas mermaid, índice de contenidos y backlinks.
- Búsqueda en vivo con resultados agrupados por documento y salto a la sección exacta.
- Búsqueda semántica opcional (Ollama o cualquier API compatible con OpenAI). Sin ella, la búsqueda es solo de texto.
- Mientras `sparck serve` está en marcha, los cambios en disco se reindexan solos.

Qué hace exactamente y qué contratos ofrece: [PRODUCT.md](PRODUCT.md). Vocabulario: [GLOSSARY.md](GLOSSARY.md).

## ¿Por qué Sparck?

El nombre es un homenaje a **Karen Spärck Jones** (Huddersfield, 1935 – Willingham, 2007), informática británica y una de las pioneras de la recuperación de información, la disciplina que estudia cómo encontrar documentos relevantes en grandes colecciones de texto. [1][2]

- **Su aportación más conocida es la IDF** (*inverse document frequency*, frecuencia inversa de documento), que publicó en 1972 [3]. Su idea: una palabra que aparece en pocos documentos dice más sobre ellos que una que aparece en casi todos, así que una coincidencia con una palabra rara debe pesar más. La IDF, sola o como parte de TF-IDF y de BM25, se usa todavía en la mayoría de los buscadores. [1][2]
- **Está dentro de esta herramienta.** La búsqueda de texto de Sparck ordena los resultados con BM25 (en SQLite FTS5), y BM25 incorpora la IDF. Cada vez que una búsqueda pone primero el documento que comparte contigo una palabra poco común, está aplicando su idea.
- **Trabajó en Cambridge** desde finales de los años 50, primero en la Cambridge Language Research Unit y desde 1974 en el Computer Laboratory, hasta jubilarse en 2002. Su trabajo tendió puentes entre la recuperación de información y la lingüística computacional. [1][4]
- **Reconocimientos**: entre otros, el Premio Gerard Salton de ACM SIGIR, el Premio Allen Newell de ACM-AAAI y la Medalla Lovelace de la British Computer Society (2007). Hoy la BCS entrega un premio con su nombre en recuperación de información. [4][5][6]
- **Defendió el lugar de las mujeres en la informática.** Su lema era «*computing is too important to be left to men*» («la informática es demasiado importante para dejarla en manos de los hombres»). [7]

El nombre se escribe sin diéresis (`sparck`) para que sea cómodo de teclear en la terminal.

Fuentes:
[1] [Obituario de Karen Spärck Jones, Computer Laboratory, Universidad de Cambridge](https://www.cl.cam.ac.uk/misc/obituaries/sparck-jones/) ·
[2] [Tait, J. I. (2007). Obituario en *Computational Linguistics* 33(3)](https://aclweb.org/anthology/J07-3001.pdf) ·
[3] [Spärck Jones, K. (1972). «A statistical interpretation of term specificity and its application in retrieval». *Journal of Documentation* 28(1), 11–21](https://doi.org/10.1108/eb026526) ·
[4] [ACM: Karen Spärck Jones gana dos premios de ACM (2007)](https://www.acm.org/media-center/2007/march/karen-sparck-jones-wins-two-acm-awards-for-advances-in-information-and-language-processing) ·
[5] [Computer Laboratory: Medalla Lovelace de la BCS (2007)](https://www.cl.cam.ac.uk/misc/news/2007/03-15-ksj.html) ·
[6] [BCS: Karen Spärck Jones Award](https://www.bcs.org/membership-and-registrations/member-communities/information-retrieval-specialist-group/awards/karen-spaerck-jones-award/) ·
[7] [IEEE Spectrum: «Computer Science, A Woman's Work»](https://spectrum.ieee.org/computer-science-a-womans-work)

## Instalación

### Descargar el ejecutable (sin Go)

1. Abre la página de [Releases](https://github.com/dduyn/sparck/releases/latest) y descarga el archivo de tu sistema: `sparck_<versión>_<sistema>_<arquitectura>`, con `.zip` en Windows y `.tar.gz` en macOS y Linux. Si tienes un Mac con Apple Silicon (M1 o posterior) elige `darwin_arm64`; si es Intel, `darwin_amd64`. En Windows y Linux, `amd64` es lo habitual.
2. Descomprímelo y haz doble clic en `sparck` (`sparck.exe` en Windows). Arranca el servidor y abre el navegador; la primera vez te pide añadir una carpeta de Markdown.
3. Opcional: comprueba la descarga con `checksums.txt` (SHA-256) y mira la versión con `sparck -version`.

Sin firma de código por ahora, así que el sistema avisa la primera vez:

- **macOS** («no se puede abrir porque no es de un desarrollador identificado»): clic derecho sobre `sparck` → **Abrir** → **Abrir**. O, desde la terminal: `xattr -d com.apple.quarantine sparck`.
- **Windows** (SmartScreen, «Windows protegió su PC»): **Más información** → **Ejecutar de todas formas**.

### Con Go

Necesitas Go 1.27 o posterior. No hace falta cgo ni ninguna base de datos externa.

```sh
go install -tags copilot_no_inprocess github.com/dduyn/sparck/cmd/sparck@latest
```

Esto deja el binario `sparck` en `$(go env GOPATH)/bin`; añade esa carpeta a tu `PATH` si no lo está.

También puedes clonar el repositorio y compilarlo:

```sh
git clone https://github.com/dduyn/sparck.git
cd sparck
go build -tags copilot_no_inprocess -o sparck ./cmd/sparck
```

## Configuración

Sparck arranca aunque no exista ningún `sparck.yaml`. Busca `-config ruta`, luego `sparck.yaml` en la carpeta actual y por último en la carpeta de usuario (`~/.config/sparck/` en Linux, `~/Library/Application Support/sparck/` en macOS, `%AppData%\sparck` en Windows); sin ninguno, arranca sin carpetas y con el índice en la carpeta de usuario. Si `-config` apunta a un archivo que no existe, también arranca sin carpetas y lo crea ahí al guardar, con el índice a su lado: útil para probar el primer arranque (`go run ./cmd/sparck -config .sparck/fresh/sparck.yaml`).

**Primer arranque.** Ejecuta `sparck` (o `sparck serve`): se abre el navegador en una pantalla de bienvenida que pide la carpeta de tu proyecto. Escribe o pega la ruta; Sparck te dice al momento si existe y cuántos `.md` contiene, propone un nombre y, al guardar, indexa y empieza a vigilar la carpeta. Después, en **Ajustes** (`/settings`) puedes añadir, editar (`include`/`exclude`) y quitar Fuentes, y ver qué archivo de configuración se usa. Guardar desde la interfaz reescribe el YAML entero: si lo habías escrito a mano con comentarios, Ajustes te avisa de que se perderán.

Para configurarlo a mano, copia el ejemplo y edítalo:

```sh
cp sparck.example.yaml sparck.yaml
```

La primera Fuente de `sparck.example.yaml` es el propio repositorio. Lo mínimo es declarar una Fuente:

```yaml
sources:
  - name: mi-proyecto
    path: ../mi-proyecto
```

Claves principales:

| Clave | Significado |
|-------|-------------|
| `server.addr` | Dirección en la que escucha la web (por defecto `127.0.0.1:7777`). |
| `index.path` | Índice SQLite (por defecto `.sparck/index.db`). Debe estar en un disco local. |
| `sources` | Carpetas con Markdown: `name`, `path`, `include`, `exclude`. Los `exclude` se suman a los de por defecto (`.git`, `node_modules`, `bin`, `obj`). |
| `classify` | Reglas glob ordenadas que asignan un Tipo a cada ruta; gana la primera que encaja. Si defines alguna, sustituyen a las de por defecto (orientadas a speckit). |
| `embeddings` | Proveedor de búsqueda semántica (ver abajo). |

Las rutas relativas se resuelven respecto al archivo de configuración. La referencia completa, con todos los valores por defecto, está en [PRODUCT.md](PRODUCT.md#configuración-sparckyaml).

### Proveedores de embeddings

| `provider` | Servicio | `endpoint` por defecto |
|------------|----------|------------------------|
| `none` | Desactivado: solo búsqueda de texto (por defecto). | – |
| `ollama` | [Ollama](https://ollama.com) local (`/api/embed`). | `http://localhost:11434` |
| `openai` | OpenAI o compatible: Azure OpenAI, LM Studio (`/embeddings`). | `https://api.openai.com/v1` |

Con Ollama:

```yaml
embeddings:
  provider: ollama
  model: nomic-embed-text
```

Con OpenAI:

```yaml
embeddings:
  provider: openai
  model: text-embedding-3-small
  api_key_env: OPENAI_API_KEY   # variable de entorno que contiene la clave
```

La clave se lee de la variable que indica `api_key_env` y nunca se guarda en el YAML. Si la pegas en la interfaz, se guarda en `credentials.json` (permisos `0600`, en la carpeta de usuario de Sparck) y el YAML solo la nombra con `api_key_ref`; si hay variable de entorno, esta tiene prioridad. Un servidor sin autenticación (por ejemplo LM Studio) solo necesita `endpoint` y `model`. Si cambias de modelo, los vectores se recalculan. Los embeddings se calculan en segundo plano; si el Proveedor no responde, la búsqueda sigue funcionando por texto.

#### Desde la interfaz

En **Ajustes → Búsqueda semántica** eliges el Proveedor entre opciones preparadas (Ninguno, OpenAI, Ollama y Otro compatible con OpenAI), que rellenan el endpoint y piden solo lo necesario. «Probar conexión» embebe un texto corto y te dice si funciona o por qué no (sin conexión, clave rechazada, modelo inexistente), y «Listar modelos» ofrece los que publica el Proveedor (Ollama y los compatibles que tengan `/models`). Al guardar se aplica sin reiniciar y los vectores se recalculan en segundo plano.

### Preguntar a la biblioteca

La página **Bibliotecario** (`/ask`) responde solo con lo que dicen tus Documentos y cita la sección. Usa un Proveedor aparte del de embeddings, que se elige en **Ajustes → Bibliotecario** y se aplica sin reiniciar: Ollama, OpenAI, otro compatible con OpenAI o GitHub Copilot. Para Copilot, [instala su programa](https://github.com/github/copilot-cli#installation), ábrelo con `copilot` e inicia sesión con `/login`; Sparck lo busca en el `PATH` (o en `COPILOT_CLI_PATH`). En el YAML es la sección `librarian`:

```yaml
librarian:
  provider: ollama          # o openai, también para servidores compatibles
  model: granite4.2:3b      # ollama pull granite4.2:3b
```

Admite `endpoint`, `api_key_env` y `api_key_ref` como `embeddings`. Con un Proveedor que no esté en tu equipo, la pregunta y hasta 4 fragmentos de tus Documentos salen hacia él. Puedes repreguntar: entonces salen también las últimas preguntas y respuestas de la página. Las conversaciones con respuesta se guardan solo en tu equipo, en `conversations.db` junto al índice; aparecen bajo la caja de preguntar y se pueden leer también sin Proveedor. Puedes borrar una o todas; su texto desaparece también del archivo.

## Uso

```sh
sparck                              # igual que `sparck serve`
sparck serve -no-open               # igual, sin abrir el navegador
sparck serve                        # abre el navegador, indexa, vigila los cambios y sirve http://127.0.0.1:7777
sparck index                        # indexa desde la terminal (y espera a los embeddings)
sparck search "facturación"         # busca desde la terminal
sparck search -type spec -source sparck -spec 001 "login"
sparck -config otra.yaml serve      # usa otro archivo de configuración
```

En la web, `/` o `Ctrl/Cmd+K` llevan a la búsqueda. Los resultados se actualizan mientras escribes y cada uno abre el documento en la sección que coincide. El indicador de estado, al pie, muestra cuántos documentos y fragmentos hay y cómo van los embeddings.

`sparck search` imprime una línea por documento (puntuación, Tipo, Título y `Fuente:ruta#ancla`), su breadcrumb y un snippet con las coincidencias entre corchetes. Termina con código `0` si va bien, `1` ante un error y `2` si el uso es incorrecto.

## Desarrollo

```sh
make help                                # lista los comandos
make run                                 # arranca con el sparck.yaml del repo
make fresh                               # arranca como la primera vez (borra .sparck/fresh/ y abre /welcome)
make build                               # compila ./sparck
make check                               # gofmt, go vet y go test -race: lo mismo que el CI
git config core.hooksPath .githooks      # una vez por clon: activa el hook pre-push
```

El hook `pre-push` ejecuta antes de cada push el comando `validate` de `.ariadna/autopilot.json` (`scripts/check.sh`; necesita `jq`) y lo cancela si algo falla, para que no llegue código roto a `main`. El CI de GitHub Actions (`.github/workflows/ci.yml`) repite esas comprobaciones en cada push a `main` y en cada pull request, y compila el binario sin cgo para Linux, macOS y Windows (amd64 y arm64).

- Arquitectura y decisiones técnicas: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) y [docs/adr/](docs/adr/). La fachada (`internal/library`) compone los módulos de `internal/`; la orquestación vive en `internal/indexer` (escritura) e `internal/retrieval` (búsqueda).
- Plan y modelo de datos: [docs/PLAN.md](docs/PLAN.md).
- Forma de trabajo (TDD, tickets en `.scratch/`): [AGENTS.md](AGENTS.md).
