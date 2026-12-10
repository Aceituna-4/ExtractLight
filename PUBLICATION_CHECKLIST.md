# Lista de comprobación antes de publicar ExtractLight

Esta carpeta contiene el código fuente preparado para una compilación de validación. No se debe anunciar como versión estable hasta completar las pruebas siguientes en Windows real.

## Bloqueantes de publicación

- [x] Elegir y añadir una licencia del proyecto: MIT (`LICENSE`). Revisar las licencias de las dependencias antes de publicar.
- [ ] Ejecutar `go mod tidy`, revisar `go.mod` y `go.sum` y confirmar las licencias de dependencias.
- [ ] Compilar el instalador en Windows 10 y Windows 11 x64 con Go 1.24 o superior; comprobar que `ExtractLight-Setup.exe` contiene `RT_GROUP_ICON` y que Windows muestra el icono en el propio EXE.
- [ ] Instalar, comprobar las seis acciones del submenú (y que cada una ejecuta su modo y destino) y desinstalar; confirmar que no quedan claves antiguas en `HKCU\\Software\\Classes\\SystemFileAssociations\\<ext>\\shell`.
- [ ] Confirmar el comportamiento en el menú compacto de Windows 11 y en «Mostrar más opciones».
- [ ] Probar archivos ZIP, RAR, RAR multipartes, 7z, TAR y flujos comprimidos anunciados.
- [ ] Probar archivos cifrados, contraseñas incorrectas, nombres Unicode, rutas largas y lotes de varios archivos.
- [ ] Verificar con hashes que los archivos comprimidos originales permanecen byte a byte intactos tras éxito, cancelación y error.
- [ ] Probar destinos con archivos existentes (deben conservarse sin sobrescritura), permisos limitados, poco espacio y rutas con enlaces/junctions.
- [ ] Comprobar en Windows real el selector nativo: cancelarlo no extrae ni pide confirmación; elegir carpeta extrae allí.
- [ ] Probar los tres modos destructivos: la confirmación aparece siempre, «No» no toca el original, y en NTFS el espacio se libera progresivamente (medir espacio libre durante la extracción). Probar también en un disco FAT/exFAT.
- [ ] Probar un destructivo con colisión de archivos ya existentes en el destino: el original puede quedar parcialmente consumido (limitación conocida, ver abajo).
- [ ] Probar que el elemento principal y las seis acciones del submenú muestran el icono integrado del ejecutable, además del separador y las etiquetas.
- [ ] Revisar el comportamiento de cancelación y la limpieza de archivos parcialmente extraídos.
- [ ] Firmar digitalmente el instalador y el ejecutable antes de distribuirlos públicamente.
- [ ] Definir un canal de soporte y una política de comunicación de vulnerabilidades.

## Limitaciones conocidas

- La integración actual usa verbos estáticos del Registro por usuario. Windows 11 puede agruparlos en «Mostrar más opciones» según la versión del Explorador.
- El instalador incluido en este repositorio se compila para Windows x64; no se ha preparado un paquete ARM64.
- En una extracción destructiva, si un archivo de salida ya existe, la extracción se detiene con error (no se sobrescribe) pero el original puede haber sido consumido en parte: no se comprueban colisiones antes de empezar.
- La versión 1.5.0 se verificó con compilación cruzada y pruebas en Linux usando un sustituto del motor de extracción, porque el entorno de preparación no podía descargar las dependencias de Go. El motor real y la integración con Explorer no se han probado.
- `go.sum` del paquete está incompleto; `build_windows.bat` y el CI ejecutan `go mod tidy` para completarlo.
