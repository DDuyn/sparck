# 07: Publicar ejecutables en GitHub Releases

**What to build:** Al crear un tag `v*`, un workflow compila Sparck para todos los sistemas y publica los archivos en una GitHub Release. El README explica cómo descargarlo y abrirlo sin Go.

**Blocked by:** 02

**Status:** done

- [x] Workflow `release.yml` con disparador en tags `v*`: compila sin cgo para linux/darwin/windows × amd64/arm64, empaqueta (`.zip` en Windows, `.tar.gz` en el resto) y sube los archivos y un `checksums.txt` (SHA-256) a la Release.
- [x] La versión se inyecta en el binario (`-ldflags -X`), `sparck -version` la muestra y la interfaz la enseña al pie.
- [x] README: sección de instalación con descarga desde Releases como primera opción; doble clic; aviso de macOS (clic derecho → Abrir o `xattr -d com.apple.quarantine sparck`) y de Windows SmartScreen.
- [x] Verificado creando un tag de prueba y descargando el binario de la Release (no forma parte de la suite).

## Cierre

- Release `v0.0.1-alpha` publicada por el workflow con los 6 archivos y `checksums.txt`; descargado `darwin_arm64`, suma SHA-256 correcta y `sparck -version` → `sparck v0.0.1-alpha`.
- Sin review con `code-review`: el ticket no toca manejo de errores ni invariantes del dominio.
