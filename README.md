# Library

Biblioteca local para tu documentación Markdown, con búsqueda híbrida: texto completo más búsqueda semántica opcional. Es un único binario Go con SQLite y htmx, sin servicios que levantar.

- Lector con árbol de navegación, tablas, código resaltado, diagramas mermaid, índice de contenidos y backlinks.
- Búsqueda en vivo con resultados agrupados por documento y salto a la sección exacta.
- Búsqueda semántica opcional (Ollama o cualquier API compatible con OpenAI). Sin ella, la búsqueda es solo de texto.
- Mientras `library serve` está en marcha, los cambios en disco se reindexan solos.

Qué hace exactamente y qué contratos ofrece: [PRODUCT.md](PRODUCT.md). Vocabulario: [GLOSSARY.md](GLOSSARY.md).

## Instalación

Necesitas Go 1.27 o posterior. No hace falta cgo ni ninguna base de datos externa.

```sh
go install github.com/DDuyn-ENC/library/cmd/library@latest
```

Esto deja el binario `library` en `$(go env GOPATH)/bin`; añade esa carpeta a tu `PATH` si no lo está.

También puedes clonar el repositorio y compilarlo:

```sh
git clone https://github.com/DDuyn-ENC/library.git
cd library
go build -o library ./cmd/library
```

## Configuración

Copia el ejemplo y edítalo:

```sh
cp library.example.yaml library.yaml
```

La primera Fuente de `library.example.yaml` es el propio repositorio. Lo mínimo es declarar una Fuente:

```yaml
sources:
  - name: mi-proyecto
    path: ../mi-proyecto
```

Claves principales:

| Clave | Significado |
|-------|-------------|
| `server.addr` | Dirección en la que escucha la web (por defecto `127.0.0.1:7777`). |
| `index.path` | Índice SQLite (por defecto `.library/index.db`). Debe estar en un disco local. |
| `sources` | Carpetas con Markdown: `name`, `path`, `include`, `exclude`. Los `exclude` se suman a los de por defecto (`.git`, `node_modules`, `bin`, `obj`). |
| `classify` | Reglas glob ordenadas que asignan un Tipo a cada ruta; gana la primera que encaja. Si defines alguna, sustituyen a las de por defecto (orientadas a speckit). |
| `embeddings` | Proveedor de búsqueda semántica (ver abajo). |

Las rutas relativas se resuelven respecto al archivo de configuración. La referencia completa, con todos los valores por defecto, está en [PRODUCT.md](PRODUCT.md#configuración-libraryyaml).

### Proveedores de embeddings

| `provider` | Servicio | `endpoint` por defecto |
|------------|----------|------------------------|
| `none` | Desactivado: solo búsqueda de texto (por defecto). | – |
| `ollama` | [Ollama](https://ollama.com) local (`/api/embed`). | `http://localhost:11434` |
| `openai` | OpenAI o compatible: Azure OpenAI, LM Studio, GitHub Models (`/embeddings`). | `https://api.openai.com/v1` |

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

La clave se lee de la variable que indica `api_key_env` y nunca se guarda en el YAML. Un servidor sin autenticación (por ejemplo LM Studio) solo necesita `endpoint` y `model`. Si cambias de modelo, los vectores se recalculan. Los embeddings se calculan en segundo plano; si el Proveedor no responde, la búsqueda sigue funcionando por texto.

## Uso

```sh
library serve                       # indexa, vigila los cambios y sirve http://127.0.0.1:7777
library index                       # indexa desde la terminal (y espera a los embeddings)
library search "facturación"        # busca desde la terminal
library search -type spec -source library -spec 001 "login"
library -config otra.yaml serve     # usa otro archivo de configuración
```

En la web, `/` o `Ctrl/Cmd+K` llevan a la búsqueda. Los resultados se actualizan mientras escribes y cada uno abre el documento en la sección que coincide. El indicador de estado, al pie, muestra cuántos documentos y fragmentos hay y cómo van los embeddings.

`library search` imprime una línea por documento (puntuación, Tipo, Título y `Fuente:ruta#ancla`), su breadcrumb y un snippet con las coincidencias entre corchetes. Termina con código `0` si va bien, `1` ante un error y `2` si el uso es incorrecto.

## Desarrollo

```sh
scripts/check.sh                         # gofmt, go vet y go test -race: lo mismo que el CI
git config core.hooksPath .githooks      # una vez por clon: activa el hook pre-push
```

El hook `pre-push` ejecuta `scripts/check.sh` antes de cada push y lo cancela si algo falla, para que no llegue código roto a `main`. El CI de GitHub Actions (`.github/workflows/ci.yml`) repite esas comprobaciones en cada push a `main` y en cada pull request, y compila el binario sin cgo para Linux, macOS y Windows (amd64 y arm64).

- Arquitectura y decisiones técnicas: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) y [docs/adr/](docs/adr/). La fachada `library` compone los módulos de `internal/`; la orquestación vive en `internal/indexer` (escritura) e `internal/retrieval` (búsqueda).
- Plan y modelo de datos: [docs/PLAN.md](docs/PLAN.md).
- Forma de trabajo (TDD, tickets en `.scratch/`): [AGENTS.md](AGENTS.md).
