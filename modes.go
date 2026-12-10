package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Este archivo concentra la lógica común a todas las plataformas: los seis
// modos del menú, el cálculo de destinos y la definición de las entradas del
// registro de Windows. No depende de la API de Windows, así que se puede probar
// con "go test" en cualquier sistema.

// DestKind indica dónde se extrae.
type DestKind int

const (
	DestHere   DestKind = iota // junto al archivo comprimido
	DestFolder                 // en una carpeta con el nombre del archivo
	DestChoose                 // en una carpeta elegida con el selector nativo
)

// Mode es una de las seis acciones del submenú.
type Mode struct {
	ID          string // argumento de línea de comandos que escribe el registro
	Dest        DestKind
	Destructive bool // true: el original se consume progresivamente
}

// Los tres primeros identificadores ya existían (1.2.0 / 1.4.0); los sufijos
// "-liberar" son la variante destructiva de cada destino.
var modes = []Mode{
	{"aqui", DestHere, false},
	{"carpeta", DestFolder, false},
	{"elegir", DestChoose, false},
	{"aqui-liberar", DestHere, true},
	{"carpeta-liberar", DestFolder, true},
	{"elegir-liberar", DestChoose, true},
}

// ParseMode traduce el argumento de la línea de comandos a un modo.
func ParseMode(id string) (Mode, bool) {
	for _, m := range modes {
		if m.ID == id {
			return m, true
		}
	}
	return Mode{}, false
}

// ---- Nombre de la carpeta automática ------------------------------------

var (
	reVol       = regexp.MustCompile(`(?i)\.part0*1$`)
	reInvalid   = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	reReserved  = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)
	tarWrappers = map[string]bool{
		".gz": true, ".bz2": true, ".xz": true, ".zst": true, ".lz4": true,
		".br": true, ".lz": true, ".sz": true, ".s2": true, ".mz": true, ".zz": true,
	}
)

// ExtractName devuelve el nombre de la carpeta para "extraer en una carpeta con
// el nombre del archivo": el nombre del comprimido sin su extensión.
//
//	Fotos.zip         -> Fotos
//	Datos.tar.gz      -> Datos
//	Libro.part1.rar   -> Libro
func ExtractName(archivePath string) string {
	// path.Base, no filepath.Base: en Windows filepath.Base interpreta "a:b.zip"
	// como una ruta con volumen ("a:") y devuelve solo "b.zip". Aquí el nombre es
	// un nombre de archivo, no una ruta, así que el ":" debe acabarse sustituyendo.
	base := path.Base(strings.ReplaceAll(archivePath, `\`, "/"))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if tarWrappers[strings.ToLower(ext)] && strings.EqualFold(filepath.Ext(stem), ".tar") {
		stem = strings.TrimSuffix(stem, filepath.Ext(stem))
	}
	stem = reVol.ReplaceAllString(stem, "")
	stem = reInvalid.ReplaceAllString(stem, "_")
	stem = strings.TrimRight(stem, " .")
	stem = strings.TrimLeft(stem, " ")
	if stem == "" {
		return "Extraido"
	}
	if reReserved.MatchString(stem) {
		stem += "_"
	}
	return stem
}

// destinationFor calcula la carpeta de salida de un archivo. chosen solo se
// usa con DestChoose.
func destinationFor(m Mode, archive, chosen string) string {
	switch m.Dest {
	case DestFolder:
		return filepath.Join(filepath.Dir(archive), ExtractName(archive))
	case DestChoose:
		return chosen
	default:
		return filepath.Dir(archive)
	}
}

// planDestinations resuelve, en este orden y sin tocar ningún archivo:
//  1. el destino (con el selector nativo si el modo lo pide);
//  2. la confirmación, solo si el modo es destructivo.
//
// Devuelve un destino por archivo. ok es false si el usuario canceló el
// selector o rechazó la confirmación: en ese caso no debe empezar nada.
// pick y confirm se inyectan para poder probar la lógica sin interfaz.
func planDestinations(m Mode, archives []string, pick func(title string) (string, bool), confirm func() bool) (dests []string, ok bool) {
	chosen := ""
	if m.Dest == DestChoose {
		title := "Elige la carpeta donde extraer"
		if len(archives) == 1 {
			title += " " + filepath.Base(archives[0])
		} else {
			title = fmt.Sprintf("%s los %d archivos", title, len(archives))
		}
		d, picked := pick(title)
		if !picked || d == "" {
			return nil, false
		}
		chosen = d
	}
	if m.Destructive && !confirm() {
		return nil, false
	}
	for _, a := range archives {
		dests = append(dests, destinationFor(m, a, chosen))
	}
	return dests, true
}

// ---- Menú contextual de Windows ------------------------------------------

const (
	shellBase = `Software\Classes\SystemFileAssociations\`
	menuKey   = "ExtractLight"
)

// menuItem es una acción del submenú. El orden de las claves ("1...", "2...")
// es el orden en que Windows las muestra.
type menuItem struct {
	key         string
	label       string
	mode        string
	separatorUp bool // línea separadora antes (inicio del grupo destructivo)
}

var menuItems = []menuItem{
	{"1aqui", "Extraer aquí", "aqui", false},
	{"2carpeta", "Extraer en una carpeta con el nombre del archivo", "carpeta", false},
	{"3elegir", "Elegir destino…", "elegir", false},
	{"4aqui-liberar", "Extraer aquí y liberar original", "aqui-liberar", true},
	{"5carpeta-liberar", "Extraer en una carpeta con el nombre del archivo y liberar original", "carpeta-liberar", false},
	{"6elegir-liberar", "Elegir destino y liberar original", "elegir-liberar", false},
}

// regValue es un valor del registro; name == "" es el predeterminado.
// Si dword es true, value es un número decimal que se escribe como REG_DWORD.
type regValue struct {
	path, name, value string
	dword             bool
}

// menuRoot es la clave del elemento principal "ExtractLight" para una extensión.
func menuRoot(ext string) string { return shellBase + ext + `\shell\` + menuKey }

// menuCommandPath es la clave \command de una acción.
func menuCommandPath(ext string, it menuItem) string {
	return menuRoot(ext) + `\shell\` + it.key + `\command`
}

// menuRegistryValues devuelve todos los valores que se escriben para una
// extensión. La instalación y la verificación usan esta misma lista, de modo
// que no pueden divergir.
func menuRegistryValues(ext, exe string) []regValue {
	quoted := `"` + exe + `"`
	icon := exe + ",0" // Icon es una ruta de recurso, no una línea de comandos.
	root := menuRoot(ext)
	vals := []regValue{
		{root, "MUIVerb", appName, false},
		{root, "Icon", icon, false},
		{root, "Position", "Bottom", false},
		{root, "SubCommands", "", false}, // marca el elemento como submenú
	}
	for _, it := range menuItems {
		verb := root + `\shell\` + it.key
		vals = append(vals, regValue{verb, "MUIVerb", it.label, false})
		vals = append(vals, regValue{verb, "Icon", icon, false})
		if it.separatorUp {
			// ECF_SEPARATORBEFORE (0x20): línea separadora antes del grupo
			// destructivo. Si Windows la ignorase, el menú sigue funcionando.
			vals = append(vals, regValue{verb, "CommandFlags", "32", true})
		}
		vals = append(vals, regValue{menuCommandPath(ext, it), "", quoted + " " + it.mode + ` "%1"`, false})
	}
	return vals
}

// menuLegacyPaths son las claves de versiones anteriores que hay que eliminar
// siempre antes de registrar y al desinstalar.
func menuLegacyPaths(ext string) []string {
	return []string{menuRoot(ext), `Software\Classes\` + ext + `\shell\` + menuKey}
}

var archiveExtensions = []string{
	".rar", ".zip", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".tbz2",
	".xz", ".txz", ".lz4", ".zst", ".br", ".lz", ".sz", ".s2", ".mz", ".zz",
}

// ---- Aviso destructivo solo la primera vez --------------------------------

// acceptedMarker es el archivo que recuerda que el usuario ya aceptó el aviso
// de la extracción destructiva. Se borra al desinstalar.
func acceptedMarker() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "ExtractLight", "destructivo-aceptado")
}

// confirmFirstTime muestra el aviso (ask) solo si el usuario no lo ha aceptado
// antes. Si acepta, lo recuerda en marker. Rechazarlo no se recuerda: volverá
// a preguntar. Si no se puede guardar la marca, simplemente pregunta cada vez.
func confirmFirstTime(marker string, ask func() bool) bool {
	if marker != "" {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	if !ask() {
		return false
	}
	if marker != "" {
		if os.MkdirAll(filepath.Dir(marker), 0o755) == nil {
			_ = os.WriteFile(marker, []byte("1"), 0o644)
		}
	}
	return true
}
