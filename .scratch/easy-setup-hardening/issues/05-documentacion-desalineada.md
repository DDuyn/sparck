# 05: Corregir la carpeta de usuario en macOS y actualizar el ADR 0005

**What to build:** `PRODUCT.md:52` dice que `credentials.json` va en `~/.config/sparck/` en macOS, pero el código usa `os.UserConfigDir()`, que allí da `~/Library/Application Support/sparck` (`internal/config/credentials.go:19`; `PRODUCT.md:31` y README ya lo dicen bien). La historia 8 de `.scratch/easy-setup/spec.md` repite el error. El ADR 0005 habla de la interfaz en futuro y no recoge `credentials.json` ni `api_key_ref`.

**Origen:** retro, hallazgo 5 (media).

**Blocked by:** —

**Status:** ready-for-agent

- [ ] `PRODUCT.md:52` da la ruta correcta por sistema operativo.
- [ ] La historia 8 de la spec de `easy-setup` corregida.
- [ ] ADR 0005 en presente y con los secretos: `credentials.json` (0600, escritura atómica), `api_key_ref`, prioridad de `api_key_env`.
