# Library

Local library for your Markdown documentation, with hybrid search (full text + semantic). A single Go binary, SQLite and htmx: no services to run.

- Reader with navigation tree, tables, highlighted code, mermaid diagrams, table of contents and backlinks.
- Live search with grouped results and jump to the exact section.
- Semantic search is optional (Ollama or any OpenAI-compatible API); without it, search is full text only.
- While `library serve` runs, edits on disk are reindexed automatically.

## Installation

```sh
go install github.com/DDuyn-ENC/library/cmd/library@latest
```

Or clone the repo and build it: `go build -o library ./cmd/library`.

## Configuration

Copy the example and edit it:

```sh
cp library.example.yaml library.yaml
```

`library.example.yaml` has the repo itself as its first source. The main settings:

| Key | Meaning |
|-----|---------|
| `server.addr` | Address to listen on (default `127.0.0.1:7777`). |
| `index.path` | SQLite index (default `.library/index.db`). |
| `sources` | Folders of Markdown: `name`, `path`, `include`, `exclude`. |
| `classify` | Ordered glob rules that assign a type to each path; the first match wins. |
| `embeddings` | Semantic search provider (see below). |

Relative paths are resolved against the configuration file.

### Embedding providers

| `provider` | Service | Default `endpoint` |
|------------|---------|--------------------|
| `none` | Disabled: full-text search only (default). | – |
| `ollama` | Local [Ollama](https://ollama.com) (`/api/embed`). | `http://localhost:11434` |
| `openai` | OpenAI or compatible: Azure OpenAI, LM Studio, GitHub Models (`/embeddings`). | `https://api.openai.com/v1` |

```yaml
embeddings:
  provider: openai
  model: text-embedding-3-small
  api_key_env: OPENAI_API_KEY   # environment variable holding the key
```

The key is read from the variable named in `api_key_env`; it is never stored in the YAML. A server without authentication (for example LM Studio) needs only `endpoint` and `model`. If you change the model, vectors are recomputed. Embeddings are computed in the background; if the provider is down, search falls back to text.

## Usage

```sh
library serve                 # index, watch for changes and serve http://localhost:7777
library index                 # index from the terminal
library search "billing"      # search from the terminal
library search -type spec -source library -spec 001 "login"
library -config other.yaml serve   # use another configuration file
```

## Development

`go test ./...` runs the whole suite. See `docs/PLAN.md` and `docs/adr/`.
