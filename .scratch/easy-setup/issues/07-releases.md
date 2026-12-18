# 07: Publicar ejecutables en GitHub Releases

**What to build:** Al crear un tag `v*`, un workflow compila Sparck para todos los sistemas y publica los archivos en una GitHub Release. El README explica cómo descargarlo y abrirlo sin Go.

**Blocked by:** 02

**Status:** ready-for-agent

- [ ] Antes de empezar (humano): renombrar el repositorio a `sparck` para que coincida con el módulo `github.com/DDuyn-ENC/sparck`.
- [ ] Workflow `release.yml` con disparador en tags `v*`: compila sin cgo para linux/darwin/windows × amd64/arm64, empaqueta (`.zip` en Windows, `.tar.gz` en el resto) y sube los archivos y un `checksums.txt` (SHA-256) a la Release.
- [ ] La versión se inyecta en el binario (`-ldflags -X`), `sparck -version` la muestra y la interfaz la enseña al pie.
- [ ] README: sección de instalación con descarga desde Releases como primera opción; doble clic; aviso de macOS (clic derecho → Abrir o `xattr -d com.apple.quarantine sparck`) y de Windows SmartScreen.
- [ ] Verificado creando un tag de prueba y descargando el binario de la Release (no forma parte de la suite).
