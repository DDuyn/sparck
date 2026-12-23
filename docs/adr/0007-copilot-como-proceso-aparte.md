# ADR 0007: GitHub Copilot responde desde un programa aparte y sin herramientas

Estado: aceptado. Comprobado con una cuenta real en Windows el 23 de diciembre de 2026; los tests usan un programa simulado que habla el protocolo del SDK.

## Contexto

Quien ya paga Copilot puede usarlo para el Bibliotecario sin otra clave. No hay una API HTTP pública: se accede con el SDK oficial (v2, «Microsoft Copilot SDK»), que maneja el mismo agente que el comando `copilot`. Es un agente pensado para leer archivos y ejecutar comandos; el Bibliotecario solo necesita que redacte.

## Decisión

- **Lo instala la persona.** Sparck no lo incluye ni lo descarga (unos 170 MB comprimido). Busca `copilot` en el `PATH`, o donde diga `COPILOT_CLI_PATH`.
- **Proceso aparte, uno por petición.** Se arranca con cada pregunta y se cierra al acabar, parar o fallar: se le pide que termine, para que cierre también los procesos que haya abierto, y se mata si se ha parado la pregunta o no hace caso. Tarda más en empezar, pero no queda nada en marcha y un fallo suyo no tumba Sparck. El SDK, por defecto, lo cargaría dentro del proceso; esa parte nativa se deja fuera con la etiqueta de compilación `copilot_no_inprocess`, que además mantiene estático el binario de Linux.
- **Sin herramientas.** La sesión lleva una lista de herramientas vacía, rechaza todo permiso, sustituye la instrucción del agente por la del Bibliotecario y apaga la configuración descubierta, las skills, los hooks, git, la memoria y la telemetría. Trabaja en una carpeta temporal vacía, que se borra.
- **No se usa `ModeEmpty`**, el modo sin herramientas del SDK: desactiva el llavero del sistema, donde está la sesión iniciada con `copilot`. Por eso se apaga cada cosa a mano, y al actualizar el SDK hay que revisar lo que ese modo apaga.
- **Sparck no ve la cuenta.** Inicia sesión la persona en el propio programa (`/login`).
- **Solo para el Bibliotecario**: no ofrece embeddings.
- El modelo recomendado es `auto`, el único que vale en todos los planes.

## Consecuencias

- La pregunta y los Fragmentos salen hacia GitHub: se avisa como con cualquier Proveedor externo (ADR 0006).
- La repregunta arranca el programa dos veces: para reescribirla y para responder.
- El programa no se arranca solo al abrir Ajustes, únicamente al pulsar «Comprobar».
- El binario crece unos 7 MB por el SDK.
