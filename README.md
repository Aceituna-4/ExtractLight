# ExtractLight 1.5.3

[![Ko-fi](https://img.shields.io/badge/Ko--fi-Apoyar-ff5e5b?logo=ko-fi&logoColor=white)](https://ko-fi.com/aceituna_4)
[![Licencia: MIT](https://img.shields.io/badge/Licencia-MIT-blue.svg)](LICENSE)

ExtractLight integra un menú contextual en cascada en el Explorador de Windows para extraer archivos comprimidos. El uso habitual se realiza desde el Explorador: no es necesario abrir una ventana principal.

## Descarga

La última versión está en [GitHub Releases](https://github.com/Aceituna-4/ExtractLight/releases). Descarga `ExtractLight-Setup.exe` y ejecútalo; no requiere permisos de administrador.

Las versiones publicadas no están firmadas digitalmente, así que SmartScreen puede mostrar un aviso. Comprueba el SHA-256 publicado en la release y elige **Más información > Ejecutar de todas formas** si confías en el archivo. El código es público y puedes compilarlo tú mismo.

## Menú contextual

Haz clic derecho en un archivo compatible y abre el único elemento **ExtractLight**. Su submenú contiene seis acciones, en dos grupos separados por una línea:

**Extracción normal** (el comprimido original se conserva intacto)

1. **Extraer aquí**: en la carpeta donde está el archivo.
2. **Extraer en una carpeta con el nombre del archivo**: crea una carpeta con el nombre del comprimido sin extensión (`Fotos.zip` → `Fotos`; `Datos.tar.gz` → `Datos`) y extrae dentro.
3. **Elegir destino…**: abre el selector de carpetas nativo de Windows.

**Extracción destructiva** (consume el original; pide confirmación)

4. **Extraer aquí y liberar original**.
5. **Extraer en una carpeta con el nombre del archivo y liberar original**.
6. **Elegir destino y liberar original**.

No hay ventana principal ni ventana propia para elegir acciones o destino: solo se abre el selector nativo de Windows cuando eliges una de las opciones «Elegir destino», y después la ventana de progreso. Si cancelas el selector, no se extrae nada y no se te pide confirmación. Con varios archivos seleccionados, «carpeta con el nombre del archivo» crea una carpeta por cada uno, y «Elegir destino» usa la misma carpeta para todos.

En Windows 11 el menú clásico puede aparecer dentro de **Mostrar más opciones**; la integración usa verbos del Registro por usuario y no se garantiza que aparezca en el menú compacto.

## Extracción normal y destructiva

La **normal** nunca modifica ni elimina el comprimido.

La **destructiva** intenta devolver al disco el espacio de los datos comprimidos a medida que se procesan, en lugar de borrar el archivo solo al final. Para ello el original se abre en lectura/escritura, se marca como disperso (archivo *sparse*) y se «perforan» los bloques ya leídos, dejando un pequeño margen por detrás del lector. Al terminar con éxito se elimina lo que quede del original (todos los volúmenes de un RAR multiparte).

La **primera vez** que aceptas una extracción destructiva se muestra un aviso (**no es reversible**) y ya no se vuelve a preguntar; la desinstalación borra esa aceptación. Si rechazas el aviso, volverá a mostrarse. Si cancelas, falla la lectura o la escritura, falta espacio en disco, hay un archivo de salida ya existente o se corta la energía a mitad de proceso, el original puede quedar parcialmente consumido y no ser recuperable. Úsalo solo si no necesitas conservar el comprimido o tienes otra copia.

Limitaciones: la liberación progresiva solo ocurre si el sistema de archivos admite archivos dispersos (NTFS/ReFS) y el formato permite saber qué datos ya no se necesitan; en caso contrario la extracción continúa y todo el espacio se recupera al eliminar el original al final. En RAR protegidos con contraseña no se libera nada hasta que el primer archivo sale completo y con CRC correcto. No está comprobado que se libere espacio en todos los formatos ni en todos los sistemas de archivos.

## Instalación

El ejecutable de instalación se llama `ExtractLight-Setup.exe`. Se instala en `%LOCALAPPDATA%\Programs\ExtractLight`, registra el menú contextual en el perfil del usuario y no requiere permisos de administrador. No crea un acceso directo en el menú Inicio. El asistente permite crear opcionalmente un acceso directo de gestión en el escritorio.

La aplicación aparece en **Configuración > Aplicaciones instaladas** y se puede desinstalar desde ahí. La desinstalación elimina las entradas de menú contextual registradas por ExtractLight y el acceso directo opcional.

## Formatos compatibles

- RAR (incluidos conjuntos RAR multipartes compatibles con el motor).
- ZIP.
- 7z (según las capacidades de la biblioteca).
- TAR y TAR comprimido: `.tar.gz` / `.tgz`, `.tar.bz2` / `.tbz2`, `.tar.xz` / `.txz`.
- Flujos comprimidos: `.gz`, `.bz2`, `.xz`, `.lz4`, `.zst`, `.br` y `.lz`.

La compatibilidad exacta depende de la variante y de las características utilizadas al crear el archivo. Los archivos cifrados pueden solicitar contraseña cuando el formato y el motor lo permiten.

## Compilar en Windows

Requisitos: Windows de 64 bits, Go 1.24 o superior y conexión a Internet durante la primera compilación para descargar las dependencias.

1. Abre esta carpeta en Windows.
2. Ejecuta `build_windows.bat`.
3. El instalador aparecerá en `dist\ExtractLight-Setup.exe`.

El flujo recomendado es el `.bat`; una compilación directa con `go build` debe ir precedida por la generación de recursos descrita abajo.

El icono no se edita a mano: `go run ./tools/icon` lo regenera desde geometría (una pluma blanca sobre una ficha verde) y escribe `ExtractLight.ico` con nueve tamaños —16, 20, 24, 32, 40, 48, 64, 128 y 256 px— y `ExtractLight-logo.png` a 1024 px. `build_windows.bat` y la CI lo ejecutan antes de generar los recursos.

Antes de compilar, el script genera desde `ExtractLight.ico` un recurso Windows nuevo con `go-winres`; no se reutiliza ningún `.syso` antiguo. El icono, el manifiesto y la versión se definen en `winres.json`: el manifiesto declara DPI de sistema y controles comunes v6, y la versión es 1.5.3.0. Go incorpora ese recurso al propio `.exe` (icono de varios tamaños, manifiesto y versión). El instalador comprueba que el icono grande y pequeño se pueden cargar desde el ejecutable y verifica que el elemento principal y las seis acciones del menú apuntan al recurso correcto. La generación requiere conexión a Internet la primera vez.
El script fija explícitamente el destino `windows/amd64` y desactiva CGO durante la compilación. Por tanto, también puede utilizarse con una instalación de Go cuyo propio ejecutable indique `windows/386`: el resultado sigue siendo un instalador de 64 bits.

## Pruebas

`go test ./...` ejecuta pruebas que no necesitan Windows: identificación de los seis modos, nombre de la carpeta, destinos, cancelación del selector, confirmación destructiva y coherencia entre las entradas del Registro que se instalan, se verifican y se eliminan. No sustituyen a una prueba real en el Explorador de Windows (ver `PUBLICATION_CHECKLIST.md`).

## Actualizar o desinstalar

Para actualizar, ejecuta el nuevo instalador y sigue el asistente; las claves de menú de versiones anteriores se eliminan antes de registrar las nuevas. Si Explorer no refleja inmediatamente los cambios, cierra y vuelve a abrir sus ventanas o reinicia el Explorador de Windows. Para desinstalar, usa **Configuración > Aplicaciones instaladas**.

## Política de firma de código

Estado actual: las versiones publicadas **no están firmadas digitalmente**. SmartScreen puede mostrar un aviso, como se explica en la sección de descarga.

El proyecto usa una licencia aprobada por OSI y no incluye componentes propietarios. Si es aceptado en el programa gratuito de [SignPath Foundation](https://signpath.org/), la firma se realizará en integración continua y quedará identificada así:

> Free code signing provided by SignPath.io, certificate by SignPath Foundation.

Roles del proyecto: *committers and reviewers*: [Aceituna-4](https://github.com/Aceituna-4); *approvers*: [Aceituna-4](https://github.com/Aceituna-4). Cada release requerirá aprobación manual antes de firmarse.

### Privacidad

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.

En concreto: ExtractLight no incluye telemetría, no comprueba actualizaciones y no envía datos. Todo el tratamiento ocurre en el equipo local. Solo se descargan dependencias al compilar desde el código fuente.

## Apoyar el proyecto

ExtractLight es gratuito y sin suscripciones. Si te resulta útil, puedes invitar a un café en [Ko-fi](https://ko-fi.com/aceituna_4). Las donaciones son opcionales y no desbloquean funciones.

## Licencia

MIT. Consulta [LICENSE](LICENSE).

## Notas de publicación

Antes de distribuir una compilación, genera el instalador en Windows y prueba la instalación, las seis acciones del menú, los formatos anunciados, la extracción de archivos cifrados, los nombres con caracteres Unicode, los lotes de archivos y la desinstalación en las versiones de Windows que se quieran admitir. La integración clásica del Registro no garantiza que el menú aparezca en el primer nivel del menú compacto de Windows 11.
