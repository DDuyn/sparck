# ADR 0004: El producto se llama Sparck

Estado: aceptado.

## Contexto

La aplicación se llamaba `library`: un nombre genérico que no se distingue en buscadores ni en la terminal, y que se confundía con el concepto del dominio, la Biblioteca. Se buscó un nombre propio. Hubo dos condiciones: que no chocara con un proyecto conocido y, por preferencia del equipo, que homenajeara a una mujer relacionada con las bibliotecas o con la búsqueda de información.

## Decisión

- El producto se llama **Sparck**, en homenaje a Karen Spärck Jones (1935–2007), pionera de la recuperación de información. Su IDF (1972) forma parte de BM25, el ranking que usa nuestra búsqueda de texto. Su biografía, con fuentes, está en el README.
- Se escribe sin diéresis en todo lo técnico: el comando `sparck`, el módulo `github.com/dduyn/sparck`, la configuración `sparck.yaml` (con su plantilla `sparck.example.yaml`) y el índice en `.sparck/index.db`.
- **«Biblioteca» sigue siendo el término del dominio** (en código, `Library`): el conjunto de Fuentes y su índice. La fachada se queda en `internal/library` y su tipo sigue siendo `library.Library`. El producto se llama Sparck; lo que abre es una biblioteca.

## Alternativas descartadas

- **Mimir** (guardián del pozo de la sabiduría en la mitología nórdica): choca con `grafana/mimir`, una base de datos de métricas en Go con más de 5.000 estrellas. Competiría en buscadores y en el `PATH`.
- **Folio**: choca con un proyecto de Go con casi 900 estrellas.
- **Moliner, Briet, Avram, Vör**: libres o casi. Se prefirió Sparck porque su relación con lo que hace la herramienta es directa (la IDF dentro de BM25).

## Consecuencias

- Quien tuviera un `library.yaml` o un índice en `.library/` debe renombrarlos a `sparck.yaml` y `.sparck/`. No hay capa de compatibilidad porque aún no hay otros usuarios.
- El repositorio vive en `github.com/dduyn/sparck` (cuenta personal), así que `go install github.com/dduyn/sparck/cmd/sparck@latest` funciona sin renombrar el repositorio original.
- Los ADR anteriores conservan las rutas de su época (`cmd/library`, paquete raíz `library`); este ADR los actualiza.
