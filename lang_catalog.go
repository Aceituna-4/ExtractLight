package main

import "fmt"

// catalog holds every user-facing string. The first column is Spanish and the
// second is English. Format verbs must match in both columns.
var catalog = map[string][2]string{
	"app.internal_error": {"Error interno: %v", "Internal error: %v"},

	"install.error":   {"No se pudo instalar:\n%v", "Could not install:\n%v"},
	"uninstall.error": {"No se pudo desinstalar:\n%v", "Could not uninstall:\n%v"},

	"cli.unknown": {"Opción desconocida: %s", "Unknown option: %s"},
	"cli.missing": {"Falta la ruta del archivo comprimido.", "Missing archive path."},

	"password.prompt": {"Escribe la contraseña de %s", "Enter the password for %s"},
	"password.retry":  {"Contraseña incorrecta. %s", "Incorrect password. %s"},

	"extract.cancelled":             {"Extracción cancelada.", "Extraction cancelled."},
	"extract.cancelled_destructive": {"Extracción cancelada. El original puede haber quedado parcialmente consumido.", "Extraction cancelled. The original may be partially consumed."},
	"extract.errors":                {"No se pudieron extraer algunos archivos:\n%s", "Some files could not be extracted:\n%s"},
	"extract.errors_destructive":    {"El original puede haber quedado parcialmente consumido.", "The original may be partially consumed."},
	"extract.errors_kept":           {"El archivo original se ha conservado.", "The original archive was kept."},
	"extract.done":                  {"Extracción completada. Archivos en:\n%s", "Extraction complete. Files are in:\n%s"},
	"extract.done_destructive":      {"El espacio del archivo original se ha liberado.", "The original archive's space has been released."},

	"title.multi": {"%s - %d archivos", "%s - %d archives"},

	"status.opening": {"Abriendo %s…", "Opening %s…"},

	"progress.preparing":         {"Preparando la extracción…", "Preparing extraction…"},
	"progress.cancelling":        {"Cancelando…", "Cancelling…"},
	"progress.cancelling_detail": {"Se detendrá en el siguiente punto seguro.", "It will stop at the next safe point."},
	"progress.safety":            {"Se libera espacio mientras se extrae, si el formato y el disco lo permiten.", "Space is freed as extraction proceeds, if the format and disk support it."},
	"progress.stats":             {"%s de %s", "%s of %s"},
	"progress.remaining":         {" · %s/s · quedan %s", " · %s/s · %s left"},
	"progress.freed":             {" · %s liberados", " · %s freed"},
	"progress.internal_error":    {"error interno: %v", "internal error: %v"},

	"button.cancel":    {"Cancelar", "Cancel"},
	"button.accept":    {"Aceptar", "OK"},
	"button.close":     {"Cerrar", "Close"},
	"button.done":      {"Listo", "Done"},
	"button.install":   {"Instalar", "Install"},
	"button.repair":    {"Reparar", "Repair"},
	"button.uninstall": {"Desinstalar", "Uninstall"},
	"button.language":  {"Idioma…", "Language…"},
	"button.support":   {"Apoyar en Ko-fi", "Support on Ko-fi"},

	"language.title":   {"Idioma", "Language"},
	"language.heading": {"Idioma de la interfaz", "Interface language"},
	"language.body":    {"Elige el idioma de ExtractLight. También se aplica al menú contextual.", "Choose the ExtractLight language. It also applies to the context menu."},
	"language.failed":  {"No se pudo guardar el idioma:\n%v", "Could not save the language:\n%v"},

	"wizard.title":          {"Instalación de ExtractLight", "ExtractLight Setup"},
	"wizard.heading":        {"Instalar ExtractLight", "Install ExtractLight"},
	"wizard.body":           {"Añade seis acciones al menú contextual de los archivos comprimidos. No requiere permisos de administrador.", "Adds six actions to the context menu of archives. No administrator rights needed."},
	"wizard.step.copy":      {"Copiar la aplicación", "Copy the application"},
	"wizard.step.shortcut":  {"Crear el acceso directo", "Create the desktop shortcut"},
	"wizard.step.menu":      {"Integrar en el menú contextual", "Add to the context menu"},
	"wizard.step.uninstall": {"Registrar en Aplicaciones instaladas", "Register in Installed apps"},
	"wizard.installing":     {"Instalando ExtractLight", "Installing ExtractLight"},
	"wizard.installing_body": {"Se copian los archivos y se prepara el Explorador. No cierres esta ventana.",
		"Copying files and updating Explorer. Do not close this window."},
	"wizard.failed":        {"La instalación no se completó", "Installation did not finish"},
	"wizard.failed_detail": {"Corrige el problema y vuelve a ejecutar el instalador.", "Fix the problem and run the installer again."},
	"wizard.done":          {"Instalación completada", "Installation complete"},
	"wizard.done_body":     {"ExtractLight ya aparece en el menú contextual de los archivos comprimidos.", "ExtractLight is now available in the context menu for archives."},
	"wizard.done_detail":   {"En Windows 11 está en «Mostrar más opciones».", "On Windows 11 it is under \"Show more options\"."},
	"wizard.busy":          {"La instalación está en curso. Espera a que termine.", "Installation is in progress. Wait for it to finish."},
	"wizard.shortcut":      {"Crear un acceso directo en el escritorio", "Create a desktop shortcut"},
	"wizard.install_dir":   {"Se instalará en %s", "Will install to %s"},
	"wizard.open_failed":   {"No se pudo abrir el asistente de instalación.", "Could not open the installer window."},

	"install.preparing": {"Preparando la instalación…", "Preparing installation…"},
	"install.folder":    {"Preparando la carpeta de ExtractLight…", "Preparing the ExtractLight folder…"},
	"install.copying":   {"Copiando los archivos de ExtractLight…", "Copying ExtractLight files…"},
	"install.shortcut":  {"Creando el acceso directo del escritorio…", "Creating the desktop shortcut…"},
	"install.menu":      {"Integrando ExtractLight en el menú contextual…", "Adding ExtractLight to the context menu…"},
	"install.register":  {"Registrando ExtractLight en Aplicaciones instaladas…", "Registering ExtractLight in Installed apps…"},
	"install.done":      {"Instalación completada.", "Installation complete."},

	"success.title":   {"Instalación de ExtractLight", "ExtractLight Setup"},
	"success.heading": {"ExtractLight se ha instalado", "ExtractLight is installed"},
	"success.body":    {"El menú contextual ya incluye las seis acciones de extracción y la aplicación está registrada en Aplicaciones instaladas. Es gratuita: tu apoyo ayuda a probarla y mantenerla.", "The context menu now includes the six extraction actions and the app is registered in Installed apps. It is free: your support helps me test and maintain it."},
	"success.hint":    {"Clic derecho en un archivo comprimido → Mostrar más opciones → ExtractLight", "Right-click an archive → Show more options → ExtractLight"},

	"uninstall.title":   {"Desinstalación de ExtractLight", "Uninstall ExtractLight"},
	"uninstall.heading": {"ExtractLight se ha desinstalado", "ExtractLight is uninstalled"},
	"uninstall.body":    {"Se han eliminado el menú contextual, la entrada en Aplicaciones instaladas y los archivos de la aplicación.", "The context menu, the Installed apps entry and the application files were removed."},

	"home.heading":           {"ExtractLight ya está instalado", "ExtractLight is already installed"},
	"home.body":              {"El menú contextual está activo. Desde aquí puedes reparar la integración o quitar la aplicación del equipo.", "The context menu is active. You can repair the integration or remove the app from this computer."},
	"home.hint":              {"Clic derecho en un archivo comprimido → Mostrar más opciones → ExtractLight", "Right-click an archive → Show more options → ExtractLight"},
	"home.repair_failed":     {"No se pudo reparar la integración:\n%s", "Could not repair the integration:\n%s"},
	"home.confirm_uninstall": {"¿Quieres desinstalar ExtractLight y quitarlo del menú contextual?", "Uninstall ExtractLight and remove it from the context menu?"},

	"destructive.confirm": {"La extracción destructiva libera espacio del archivo original mientras extrae y no se puede deshacer.\n\nSi la cancelas o algo falla (contraseña, disco lleno, archivo dañado, corte de corriente), el original puede quedar inservible. Si termina bien, se borra lo que quede.\n\nAlgunos formatos y discos no permiten liberar por partes.\n\n¿Quieres continuar?",
		"Destructive extraction frees space from the original archive as it extracts and cannot be undone.\n\nIf you cancel it or something fails (password, full disk, damaged archive, power loss), the original may become unusable. If it completes, the remainder is deleted.\n\nSome formats and disks cannot free space incrementally.\n\nDo you want to continue?"},

	"password.label": {"Contraseña", "Password"},

	"menu.extract_here":        {"Extraer aquí", "Extract here"},
	"menu.extract_folder":      {"Extraer en una carpeta con el nombre del archivo", "Extract to a folder named after the archive"},
	"menu.choose":              {"Elegir destino…", "Choose destination…"},
	"menu.extract_here_free":   {"Extraer aquí y liberar original", "Extract here and free the original"},
	"menu.extract_folder_free": {"Extraer en una carpeta con el nombre del archivo y liberar original", "Extract to a folder named after the archive and free the original"},
	"menu.choose_free":         {"Elegir destino y liberar original", "Choose destination and free the original"},

	"picker.one":      {"Elige la carpeta donde extraer %s", "Choose where to extract %s"},
	"picker.many":     {"Elige la carpeta donde extraer los %d archivos", "Choose where to extract the %d archives"},
	"folder.fallback": {"Extraído", "Extracted"},

	"err.reg_create":     {"no se pudo crear HKCU\\%s (código %d)", "could not create HKCU\\%s (code %d)"},
	"err.reg_write":      {"no se pudo escribir HKCU\\%s (código %d)", "could not write HKCU\\%s (code %d)"},
	"err.reg_open":       {"no se pudo abrir HKCU\\%s (código %d)", "could not open HKCU\\%s (code %d)"},
	"err.reg_read":       {"no se pudo leer HKCU\\%s\\%s (código %d)", "could not read HKCU\\%s\\%s (code %d)"},
	"err.reg_value":      {"no se pudo leer el valor HKCU\\%s\\%s (código %d)", "could not read the value HKCU\\%s\\%s (code %d)"},
	"err.reg_type":       {"HKCU\\%s\\%s no es REG_SZ", "HKCU\\%s\\%s is not REG_SZ"},
	"err.shortcut":       {"no se pudo crear el acceso directo %s: %v %s", "could not create shortcut %s: %v %s"},
	"err.open_self":      {"no se pudo abrir el instalador: %w", "could not open the installer: %w"},
	"err.prepare_folder": {"no se pudo preparar la carpeta de instalación: %w", "could not prepare the installation folder: %w"},
	"err.close_running":  {"cierra ExtractLight antes de actualizarlo y vuelve a intentarlo: %w", "close ExtractLight before updating it and try again: %w"},
	"err.no_icon":        {"el ejecutable no contiene el icono de ExtractLight. Vuelve a compilar con build_windows.bat para generar los recursos de Windows", "the executable has no ExtractLight icon. Rebuild with build_windows.bat to generate the Windows resources"},
	"err.mkdir":          {"no se pudo crear la carpeta de instalación: %w", "could not create the installation folder: %w"},
	"err.exe_missing":    {"el ejecutable no aparece en la carpeta de instalación: %w", "the executable is missing from the installation folder: %w"},
	"err.final_check":    {"verificación final: %w", "final check: %w"},
	"err.root_icon":      {"el icono principal de ExtractLight no quedó registrado correctamente para %s", "the main ExtractLight icon was not registered correctly for %s"},
	"err.action_missing": {"no se registró la acción «%s» de ExtractLight para %s", "the \"%s\" ExtractLight action was not registered for %s"},
	"err.action_icon":    {"el icono de la acción «%s» no quedó registrado correctamente para %s", "the icon for the \"%s\" action was not registered correctly for %s"},

	"status.no_free":        {"No se pudo liberar más espacio en este disco; la extracción continúa.", "Could not free more space on this disk; extraction continues."},
	"status.reading":        {"Leyendo contenido comprimido…", "Reading compressed contents…"},
	"status.decompressing":  {"Descomprimiendo: %s", "Decompressing: %s"},
	"status.finalizing_zip": {"Finalizando archivo ZIP…", "Finalizing ZIP archive…"},
	"status.finalizing_7z":  {"Finalizando archivo 7z…", "Finalizing 7z archive…"},
	"status.rar_keep":       {"Extrayendo RAR; el original se conservará…", "Extracting RAR; the original will be kept…"},
	"status.rar_free":       {"Extrayendo y liberando espacio del RAR en tiempo real…", "Extracting and freeing RAR space in real time…"},
	"status.extracting":     {"Extrayendo: %s", "Extracting: %s"},
	"status.freeing_rest":   {"Liberando el espacio restante del RAR…", "Freeing the remaining RAR space…"},
	"status.no_punch":       {"Extrayendo. Este disco no permite liberar bloques progresivamente; el RAR se eliminará al finalizar.", "Extracting. This disk cannot free blocks incrementally; the RAR will be deleted when finished."},
	"status.done_keep":      {"Extracción completada; archivo original conservado.", "Extraction complete; original archive kept."},
	"status.done_freed":     {"Extracción completada; espacio del original liberado.", "Extraction complete; original archive space released."},
	"status.freeing":        {"Liberando datos ya extraídos: %s", "Freeing already extracted data: %s"},
	"status.freeing_7z":     {"Liberando flujo 7z ya extraído…", "Freeing already extracted 7z stream…"},

	"err.remove_failed":   {"la extracción terminó, pero no se pudo eliminar el comprimido %s: %w", "extraction finished, but the archive %s could not be removed: %w"},
	"err.bad_password":    {"contraseña incorrecta o que falta", "incorrect or missing password"},
	"err.unsafe_path":     {"ruta insegura: enlace simbólico en destino (%s)", "unsafe path: symlink in destination (%s)"},
	"err.unsafe_inside":   {"ruta insegura dentro del archivo: %s", "unsafe path inside the archive: %s"},
	"err.exists_in_dest":  {"ya existe un archivo con ese nombre en el destino: %s", "a file with that name already exists in the destination: %s"},
	"err.no_permission":   {"no hay permisos para escribir en la carpeta de destino: %w", "no permission to write to the destination folder: %w"},
	"err.zip_offset":      {"no se pudo localizar el contenido de %s: %w", "could not locate the contents of %s: %w"},
	"err.remove_original": {"extracción completada, pero no se pudo eliminar el original: %w", "extraction complete, but the original could not be removed: %w"},
	"err.unsupported":     {"formato no compatible o archivo dañado: %w", "unsupported format or damaged archive: %w"},
	"err.not_extractable": {"el formato %s no es un archivo extraíble", "%s is not an extractable archive"},
	"err.bad_name":        {"nombre de archivo de salida no válido", "invalid output file name"},
	"err.zip_damaged":     {"ZIP dañado o no compatible: %w", "damaged or unsupported ZIP: %w"},
	"err.zip_bounds":      {"datos ZIP fuera de los límites: %s", "ZIP data out of bounds: %s"},
	"err.7z_header":       {"no se encontró la cabecera 7z", "7z header not found"},
	"err.7z_bounds":       {"cabecera 7z fuera de los límites", "7z header out of bounds"},
	"err.7z_damaged":      {"7z dañado, cifrado o no compatible: %w", "damaged, encrypted or unsupported 7z: %w"},

	"console.items":       {"  %s  elementos %d/%d  liberado %s", "  %s  items %d/%d  freed %s"},
	"console.read":        {"  %s  leído %s / %s  liberado %s", "  %s  read %s / %s  freed %s"},
	"console.installed":   {"ExtractLight instalado y listo.", "ExtractLight installed and ready."},
	"console.uninstalled": {"ExtractLight desinstalado.", "ExtractLight uninstalled."},
	"console.already":     {"ExtractLight ya está instalado.", "ExtractLight is already installed."},
	"err.windows_only":    {"solo disponible en Windows", "only available on Windows"},
	"console.usage":       {"uso: extractlight here|folder|choose|here-free|folder-free|choose-free archivo", "usage: extractlight here|folder|choose|here-free|folder-free|choose-free archive"},
}

// errorf builds an error from a catalog format. Callers pass arguments, so the
// translation may use %w without going through tr's formatting step.
func errorf(key string, args ...any) error {
	return fmt.Errorf(tr(key), args...)
}
