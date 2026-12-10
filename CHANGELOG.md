# Historial de cambios

## 1.5.3 - Publicación: manifiesto propio y avisos coherentes

- El manifiesto pasa a declarar consciencia de DPI de sistema (`system`), que es la que asume el diseño: toda la interfaz se calcula una vez con el DPI del sistema y Windows escala la ventana completa en monitores con otra escala. Antes se declaraba `permonitorv2,system`, que activaba el modo por monitor sin que el código lo gestionara.
- El manifiesto y la versión se generan desde `winres.json` con `go-winres make`; el script y la CI usan ese archivo en lugar de `go-winres simply`. Se mantienen el icono, la descripción, el nivel de ejecución y los controles comunes v6.
- Nuevo logo e icono: una pluma blanca sobre una ficha verde redondeada. La compilación lo regenera con `tools/icon`.
- El aviso ámbar del progreso destructivo ya no promete liberación progresiva incondicional: indica que ocurre «si el formato y el disco lo permiten», en línea con la confirmación y la documentación.
- El aviso de la extracción destructiva aclara que el espacio se libera poco a poco mientras extrae, salvo en formatos o discos que no lo permiten.
- Versión 1.5.3.0 en el ejecutable y en Aplicaciones instaladas.

## 1.5.2 - Identidad visual y recursos de icono

- Nueva identidad: un bloque macizo con una ranura de luz, legible a 16 px y sin contenedor, borde ni sombra. El icono se genera por código en `tools/icon` (geometría con antialiasing) en nueve tamaños, incluidos 20 y 40 px para escalados del 125 % y 150 %.
- Interfaz plana y nativa: una sola superficie, un acento, Segoe UI y ninguna etiqueta publicitaria. La ventana sigue el tema claro/oscuro del sistema y la barra de título se ajusta con DWM.
- El progreso usa una barra propia de 6 px: pista, tramo procesado y, en modo destructivo, el espacio ya devuelto al disco en otro tono. Añade porcentaje, velocidad, tiempo restante y un aviso ámbar solo cuando el original se va a borrar.
- El asistente de instalación muestra los cuatro pasos reales con su estado (`○`, `•`, `✓`, `✗`, `–`), sin barras simuladas, y el acceso directo es opcional.
- Se declara la consciencia de DPI de sistema y todo el diseño se escala desde el DPI del sistema; en monitores con otra escala Windows ajusta la ventana completa.
- Se corrige `ExtractName` en Windows: `filepath.Base` interpretaba `a:b.zip` como una ruta con volumen y devolvía `b.zip`.
- El acceso directo del escritorio usa la carpeta conocida del sistema, también cuando OneDrive redirige las carpetas del perfil.
- `humanBytes` muestra también TB.
- Los valores `Icon` del menú contextual guardan la ruta del ejecutable sin comillas y el índice del recurso (`,0`), no una línea de comandos.
- La instalación comprueba que el ejecutable contiene el icono y verifica la ruta de icono escrita en el elemento principal y en cada acción.
- La compilación elimina cualquier `.syso` previo y genera uno nuevo desde `ExtractLight.ico` con `go-winres`; el ejecutable resultante incluye el recurso de icono, el manifiesto y la versión.
- El script fija `GOOS=windows`, `GOARCH=amd64` y `CGO_ENABLED=0` al compilar, por lo que una instalación de Go que se identifique como `windows/386` genera igualmente el ejecutable Windows x64.

## 1.5.1 — Corrección del submenú

- El elemento «ExtractLight» se abría como una acción simple y Windows mostraba «Este archivo no tiene una aplicación asociada». El submenú se registra ahora con subclaves `shell` anidadas y `SubCommands` en lugar de `ExtendedSubCommandsKey`.
- El icono se indica también en cada acción del submenú.

## 1.5.0 — Seis acciones: tres destinos en modo normal y destructivo

- El submenú de ExtractLight pasa a tener seis acciones en dos grupos: *Extraer aquí*, *Extraer en una carpeta con el nombre del archivo*, *Elegir destino…* y sus tres variantes «… y liberar original».
- Nuevos modos de línea de comandos: `carpeta`, `elegir`, `carpeta-liberar`, `elegir-liberar` (se mantienen `aqui` y `aqui-liberar`). La lógica de modos, destinos y entradas del Registro se centraliza en `modes.go`.
- «Elegir destino» usa el selector de carpetas nativo de Windows. Cancelarlo termina sin extraer y sin pedir confirmación.
- El aviso destructivo se aplica a las tres acciones destructivas, se muestra solo la primera vez que se acepta (se recuerda en `%APPDATA%\\ExtractLight`), se pide después de elegir el destino y tiene «No» como botón por defecto; el texto advierte de que no es reversible.
- La carpeta automática quita también `.tar.*` y `.partN`, sustituye caracteres no válidos en Windows y evita nombres reservados.
- Con varios archivos seleccionados, «carpeta con el nombre del archivo» crea una carpeta por archivo.
- Instalación, verificación y desinstalación comparten una única lista de entradas del Registro; se corrige la verificación final, que seguía comprobando claves de la 1.2.0. Se añade separador antes del grupo destructivo.
- Corrección: `ui_windows.go` importaba `path/filepath` sin usarlo y no compilaba para Windows.
- Se añaden pruebas automáticas (`modes_test.go`).
- No se ha modificado el motor de extracción (`extract.go`, `extract_generic.go`, `punch_*.go`) salvo mover `ExtractName`.

## 1.4.0 — Extracción dual compacta

- El submenú contextual se simplifica a dos acciones: extracción normal y extracción destructiva.
- La extracción normal conserva intacto el archivo comprimido.
- La extracción destructiva libera progresivamente bloques ya consumidos cuando el formato y el sistema de archivos lo permiten; al completar correctamente elimina el resto del original.
- Se solicita confirmación antes de consumir el archivo original.
- La ventana de progreso distingue entre espacio procesado y espacio liberado.
- Se mantiene la protección contra sobrescritura y la validación de rutas de salida.


## 1.3.0 — Revisión de seguridad y preparación de publicación

- La extracción conserva el archivo comprimido original; ya no perfora ni elimina el origen.
- Los comprimidos se abren en modo de solo lectura.
- Se valida la ruta de salida y se rechazan enlaces simbólicos preexistentes dentro del destino.
- La ventana de progreso informa de forma explícita de que el original se conserva.
- La ventana de progreso deja de forzarse siempre en primer plano.
- Se limpia y actualiza la documentación para reflejar el comportamiento real.
- Se añade un flujo de CI para probar, analizar y compilar en Windows con Go 1.24.

## 1.2.0

- Menú contextual en cascada con tres acciones.
- Icono y paleta verde bosque / lima.
- Ventana de progreso con identidad visual ExtractLight.
