# ADR 0003: Library es una aplicación; la fachada vive en `internal/library`

Estado: aceptado. Sustituye la ubicación de la fachada que fijaban el [ADR 0001](0001-arquitectura-modulos-profundos.md) §1 («paquete raíz `library`») y el [ADR 0002](0002-orquestacion-en-indexer-y-retrieval.md) §1. El producto pasó a llamarse Sparck en el [ADR 0004](0004-nombre-sparck.md): las rutas `github.com/DDuyn-ENC/library` y `cmd/library` de este texto son hoy `github.com/dduyn/sparck` y `cmd/sparck` (el repositorio se trasladó a la cuenta personal `dduyn`).

## Contexto

La fachada estaba en la raíz del módulo, así que cualquier proyecto podía importarla como `github.com/DDuyn-ENC/library`. En Go, un paquete fuera de `internal/` es una API pública: comunica que está pensado para importarse y obliga a mantenerlo estable. Library no es una librería para otros proyectos, sino una aplicación con su propia CLI y su propia web. Los únicos que importan la fachada son `cmd/library`, `internal/web` y `tests/`, todos dentro del mismo módulo.

## Decisión

- La fachada pasa de la raíz a `internal/library`. Sigue siendo el paquete `library`, la única interfaz que usan la CLI y la web, y la raíz de composición. Solo cambia su ruta de importación: `github.com/DDuyn-ENC/library/internal/library`.
- El módulo no exporta ningún paquete importable. La raíz contiene solo `go.mod`, `cmd/`, `internal/`, la documentación, los scripts y la configuración de ejemplo.
- Las demás reglas de los ADR 0001 y 0002 (dependencias, SQL, tests, idioma) no cambian.

## Alternativas descartadas

- **Dejarla en la raíz.** Es correcto en Go cuando el módulo es también una librería. No es el caso, y prometería una API que nadie mantiene.
- **`pkg/library` u otra carpeta fuera de `internal/`.** `pkg/` no es una convención oficial de Go y seguiría siendo importable.
- **`internal/app`.** Obligaría a cambiar todas las llamadas (`library.Open` → `app.Open`). Con `internal/library` solo cambian las importaciones.

## Consecuencias

- `go install github.com/DDuyn-ENC/library/cmd/library@latest` y el uso de la CLI no cambian.
- Si algún día Library debe poder usarse como librería, se vuelve a sacar la fachada a la raíz con otro ADR, asumiendo el compromiso de mantener su API estable.
