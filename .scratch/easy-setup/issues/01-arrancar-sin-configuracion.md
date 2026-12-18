# 01: Arrancar sin configuración

**What to build:** `sparck` arranca aunque no exista ningún `sparck.yaml`. La configuración se busca en este orden: `-config ruta`, `sparck.yaml` en la carpeta actual y `sparck.yaml` en la carpeta de usuario (`os.UserConfigDir()/sparck`). Si no hay ninguno, se usan los valores por defecto con cero Fuentes y el índice va a la carpeta de usuario. Ejecutar `sparck` sin subcomando equivale a `sparck serve`. Es la base del doble clic.

**Blocked by:** —

**Status:** done

- [x] El cargador público resuelve la ruta de configuración en el orden indicado y devuelve qué archivo usa (o dónde lo creará al primer guardado). La carpeta de usuario es inyectable para los tests.
- [x] Cero Fuentes deja de ser un error de validación; `Open` funciona con cero Fuentes e `Index` devuelve un informe vacío.
- [x] `sparck` sin argumentos arranca `serve`; `-config` sigue funcionando.
- [x] `sparck index` y `sparck search` sin Fuentes terminan con código `1` y un mensaje en castellano que remite a `sparck serve` para configurarlo.
- [x] Sin Fuentes, `/` muestra un aviso provisional («no hay carpetas configuradas»); la bienvenida de verdad llega en el ticket 05.
- [x] ADR 0005: la configuración vive en la carpeta de usuario y se podrá editar desde la interfaz.
- [x] `PRODUCT.md` (contrato de configuración y CLI) y README actualizados.

## Comments

- Hecho en 4 commits (`FindConfig` y cero Fuentes, aviso en `/`, CLI sin subcomando, documentación y ADR 0005). Tests: `tests/configresolve_test.go`, `tests/webnosources_test.go`, `cmd/sparck/main_test.go` (la CLI se prueba con un `env` inyectable; es el único test fuera de `tests/` porque `main` no se puede importar).
- Review no hecha: el cambio es pequeño y no toca invariantes del dominio; solo se retira la regla «al menos una Fuente».
- Decisión menor: sin `sparck.yaml`, el índice por defecto es `<carpeta de usuario>/.sparck/index.db`, coherente con la regla de resolverlo junto al archivo de configuración.
