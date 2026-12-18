# 02: Abrir el navegador al arrancar

**What to build:** Al ejecutar `sparck serve` (o hacer doble clic) se abre el navegador en la dirección del servidor. Si la dirección ya la usa otra instancia de Sparck, se abre el navegador en ella y el proceso termina sin error.

**Blocked by:** 01

**Status:** done

- [x] `serve` abre el navegador cuando el servidor ya escucha; `-no-open` lo evita.
- [x] La apertura del navegador es una función inyectable: los tests comprueban si se llama y con qué URL, sin abrir nada.
- [x] Dirección ocupada por Sparck (responde a `/status` como Sparck): abre el navegador en ella y termina con código `0` y un mensaje («Sparck ya está en marcha en …»).
- [x] Dirección ocupada por otro programa: termina con código `1` y un mensaje claro que sugiere cambiar `server.addr`.
- [x] Funciona en macOS (`open`), Linux (`xdg-open`) y Windows; si falla al abrir, solo se avisa y el servidor sigue.
- [x] `PRODUCT.md` y README actualizados.

## Comments

- Tests en `cmd/sparck/serve_test.go` (apertura y `-no-open`, instancia de Sparck ya en marcha, puerto ocupado por otro programa, fallo del navegador) y `tests/webnosources_test.go` (`X-Sparck` en `/status`).
- Contrato nuevo en `PRODUCT.md`: la cabecera `X-Sparck` identifica a Sparck en `/status`. `serve` ahora escucha antes de indexar, para fallar rápido con el puerto ocupado.
- Review no hecha: cambio acotado a la CLI, sin invariantes del dominio. El error de «puerto ocupado» sí es manejo de errores, pero es un único mensaje cubierto por test.
