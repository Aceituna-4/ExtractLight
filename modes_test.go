package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseModeSixActions(t *testing.T) {
	want := map[string]Mode{
		"aqui":            {"aqui", DestHere, false},
		"carpeta":         {"carpeta", DestFolder, false},
		"elegir":          {"elegir", DestChoose, false},
		"aqui-liberar":    {"aqui-liberar", DestHere, true},
		"carpeta-liberar": {"carpeta-liberar", DestFolder, true},
		"elegir-liberar":  {"elegir-liberar", DestChoose, true},
	}
	if len(modes) != 6 {
		t.Fatalf("debe haber 6 modos, hay %d", len(modes))
	}
	for id, w := range want {
		got, ok := ParseMode(id)
		if !ok || got != w {
			t.Errorf("ParseMode(%q) = %+v, %v; quiero %+v", id, got, ok, w)
		}
	}
	for _, bad := range []string{"", "liberar", "AQUI", "instalar", "aqui "} {
		if _, ok := ParseMode(bad); ok {
			t.Errorf("ParseMode(%q) no debería ser válido", bad)
		}
	}
}

func TestOnlyLiberarModesAreDestructive(t *testing.T) {
	for _, m := range modes {
		if m.Destructive != strings.HasSuffix(m.ID, "-liberar") {
			t.Errorf("%s: Destructive=%v inconsistente con su nombre", m.ID, m.Destructive)
		}
	}
	// Cada destino existe en ambos modos.
	seen := map[[2]int]bool{}
	for _, m := range modes {
		d := 0
		if m.Destructive {
			d = 1
		}
		seen[[2]int{int(m.Dest), d}] = true
	}
	if len(seen) != 6 {
		t.Errorf("las tres ubicaciones deben existir en ambos modos; combinaciones: %d", len(seen))
	}
}

func TestExtractName(t *testing.T) {
	cases := map[string]string{
		"Fotos.zip":               "Fotos",
		`C:\x\Fotos.ZIP`:          "Fotos",
		"/a/b/Datos.tar.gz":       "Datos",
		"Datos.tar.zst":           "Datos",
		"Datos.tgz":               "Datos",
		"Libro.part1.rar":         "Libro",
		"Libro.part01.rar":        "Libro",
		"Libro.part001.rar":       "Libro",
		"mi.archivo.v2.7z":        "mi.archivo.v2",
		"informe.txt.gz":          "informe.txt",
		"nombre con espacios.rar": "nombre con espacios",
		"CON.zip":                 "CON_",
		"fin.punto..zip":          "fin.punto",
		".zip":                    "Extraido",
		"a:b.zip":                 "a_b",
	}
	for in, want := range cases {
		if got := ExtractName(in); got != want {
			t.Errorf("ExtractName(%q) = %q; quiero %q", in, got, want)
		}
	}
}

func TestDestinationFor(t *testing.T) {
	a := filepath.Join("data", "Fotos.zip")
	here, _ := ParseMode("aqui")
	folder, _ := ParseMode("carpeta-liberar")
	choose, _ := ParseMode("elegir")
	if got := destinationFor(here, a, "X"); got != "data" {
		t.Errorf("aqui: %q", got)
	}
	if got := destinationFor(folder, a, "X"); got != filepath.Join("data", "Fotos") {
		t.Errorf("carpeta: %q", got)
	}
	if got := destinationFor(choose, a, "X"); got != "X" {
		t.Errorf("elegir: %q", got)
	}
}

type fakeUI struct {
	pickCalls, confirmCalls int
	pickDir                 string
	pickOK, confirmOK       bool
}

func (f *fakeUI) pick(string) (string, bool) { f.pickCalls++; return f.pickDir, f.pickOK }
func (f *fakeUI) confirm() bool              { f.confirmCalls++; return f.confirmOK }

func plan(id string, f *fakeUI, files ...string) ([]string, bool) {
	m, _ := ParseMode(id)
	return planDestinations(m, files, f.pick, f.confirm)
}

func TestNormalModesNeverConfirmNorArmDestructive(t *testing.T) {
	for _, id := range []string{"aqui", "carpeta", "elegir"} {
		m, _ := ParseMode(id)
		if m.Destructive {
			t.Fatalf("%s no debe ser destructivo", id)
		}
		f := &fakeUI{pickDir: "D", pickOK: true, confirmOK: false}
		if _, ok := plan(id, f, "a.zip"); !ok {
			t.Errorf("%s: el modo normal no depende de la confirmación", id)
		}
		if f.confirmCalls != 0 {
			t.Errorf("%s: no debe pedir confirmación destructiva", id)
		}
	}
}

func TestDestructiveModesAlwaysConfirm(t *testing.T) {
	for _, id := range []string{"aqui-liberar", "carpeta-liberar", "elegir-liberar"} {
		f := &fakeUI{pickDir: "D", pickOK: true, confirmOK: false}
		if _, ok := plan(id, f, "a.zip"); ok {
			t.Errorf("%s: sin confirmación no debe continuar", id)
		}
		if f.confirmCalls != 1 {
			t.Errorf("%s: debe pedir confirmación exactamente una vez (%d)", id, f.confirmCalls)
		}
		f = &fakeUI{pickDir: "D", pickOK: true, confirmOK: true}
		if _, ok := plan(id, f, "a.zip"); !ok || f.confirmCalls != 1 {
			t.Errorf("%s: con confirmación debe continuar", id)
		}
	}
}

func TestCancelPickerStartsNothing(t *testing.T) {
	for _, id := range []string{"elegir", "elegir-liberar"} {
		f := &fakeUI{pickOK: false, confirmOK: true}
		dests, ok := plan(id, f, "a.zip")
		if ok || dests != nil {
			t.Errorf("%s: cancelar el selector no debe iniciar la extracción", id)
		}
		if f.confirmCalls != 0 {
			t.Errorf("%s: si se cancela el selector no se pide confirmación", id)
		}
	}
	// Una carpeta vacía devuelta por el selector tampoco es válida.
	f := &fakeUI{pickDir: "", pickOK: true, confirmOK: true}
	if _, ok := plan("elegir", f, "a.zip"); ok {
		t.Error("destino vacío debe tratarse como cancelación")
	}
}

func TestPickerOnlyForChooseModes(t *testing.T) {
	for _, m := range modes {
		f := &fakeUI{pickDir: "D", pickOK: true, confirmOK: true}
		planDestinations(m, []string{"a.zip"}, f.pick, f.confirm)
		if (f.pickCalls == 1) != (m.Dest == DestChoose) {
			t.Errorf("%s: selector llamado %d veces", m.ID, f.pickCalls)
		}
	}
}

func TestMultipleArchivesDestinations(t *testing.T) {
	f := &fakeUI{pickOK: true, confirmOK: true}
	d, _ := plan("carpeta", f, filepath.Join("x", "A.zip"), filepath.Join("y", "B.7z"))
	if len(d) != 2 || d[0] != filepath.Join("x", "A") || d[1] != filepath.Join("y", "B") {
		t.Errorf("una carpeta por archivo: %v", d)
	}
	f = &fakeUI{pickDir: "Z", pickOK: true, confirmOK: true}
	d, _ = plan("elegir-liberar", f, "A.zip", "B.zip")
	if len(d) != 2 || d[0] != "Z" || d[1] != "Z" || f.pickCalls != 1 {
		t.Errorf("destino elegido común: %v (%d selecciones)", d, f.pickCalls)
	}
}

func TestMenuHasSixActionsMatchingModes(t *testing.T) {
	if len(menuItems) != 6 {
		t.Fatalf("el submenú debe tener 6 acciones, tiene %d", len(menuItems))
	}
	keys := map[string]bool{}
	var prev string
	for i, it := range menuItems {
		if keys[it.key] {
			t.Errorf("clave duplicada %s", it.key)
		}
		keys[it.key] = true
		if it.key <= prev {
			t.Errorf("las claves deben ordenarse alfabéticamente: %s tras %s", it.key, prev)
		}
		prev = it.key
		m, ok := ParseMode(it.mode)
		if !ok || m != modes[i] {
			t.Errorf("acción %d (%s) no corresponde al modo %s", i+1, it.key, modes[i].ID)
		}
		if it.separatorUp != (i == 3) {
			t.Errorf("el separador debe preceder solo al primer elemento destructivo (acción %d)", i+1)
		}
	}
	wantLabels := []string{
		"Extraer aquí",
		"Extraer en una carpeta con el nombre del archivo",
		"Elegir destino…",
		"Extraer aquí y liberar original",
		"Extraer en una carpeta con el nombre del archivo y liberar original",
		"Elegir destino y liberar original",
	}
	for i, l := range wantLabels {
		if menuItems[i].label != l {
			t.Errorf("etiqueta %d: %q", i+1, menuItems[i].label)
		}
	}
}

func TestRegistryValues(t *testing.T) {
	exe := `C:\Users\x y\AppData\Local\Programs\ExtractLight\ExtractLight.exe`
	for _, ext := range archiveExtensions {
		vals := menuRegistryValues(ext, exe)
		root := menuRoot(ext)
		mains, cmds := 0, 0
		iconCount := 0
		for _, v := range vals {
			if v.name == "Icon" {
				iconCount++
				if v.value != exe+",0" {
					t.Errorf("%s: Icon debe ser una ruta de recurso sin comillas: %q", ext, v.value)
				}
			}
			if v.path == root && v.name == "MUIVerb" {
				mains++
				if v.value != "ExtractLight" {
					t.Errorf("%s: elemento principal %q", ext, v.value)
				}
			}
			if strings.HasSuffix(v.path, `\command`) {
				cmds++
			}
		}
		hasSub := false
		for _, v := range vals {
			if v.path == root && v.name == "SubCommands" {
				hasSub = true
			}
			if strings.Contains(v.path, "ExtendedSubCommandsKey") {
				t.Errorf("%s: no debe usarse ExtendedSubCommandsKey", ext)
			}
		}
		if !hasSub {
			t.Errorf("%s: falta SubCommands en el elemento principal", ext)
		}
		if mains != 1 {
			t.Errorf("%s: debe haber un único elemento principal, hay %d", ext, mains)
		}
		if iconCount != len(menuItems)+1 {
			t.Errorf("%s: debe haber un icono en el elemento principal y en las seis acciones, hay %d", ext, iconCount)
		}
		if cmds != 6 {
			t.Errorf("%s: debe haber 6 comandos, hay %d", ext, cmds)
		}
		// Cada comando pasa el modo correcto y la ruta citada; la verificación
		// consulta exactamente las claves escritas.
		written := map[string]string{}
		for _, v := range vals {
			if v.name == "" {
				written[v.path] = v.value
			}
		}
		for _, it := range menuItems {
			got, ok := written[menuCommandPath(ext, it)]
			want := `"` + exe + `" ` + it.mode + ` "%1"`
			if !ok || got != want {
				t.Errorf("%s/%s: comando %q; quiero %q", ext, it.key, got, want)
			}
		}
	}
}

func TestOnlyOneTopLevelEntryPerExtensionAndLegacyCleanup(t *testing.T) {
	for _, ext := range archiveExtensions {
		for _, v := range menuRegistryValues(ext, "x.exe") {
			if !strings.HasPrefix(v.path, menuRoot(ext)) {
				t.Errorf("%s: clave fuera del elemento principal: %s", ext, v.path)
			}
		}
		legacy := menuLegacyPaths(ext)
		if legacy[0] != menuRoot(ext) {
			t.Errorf("%s: la desinstalación debe borrar la raíz del menú", ext)
		}
	}
	// Las claves antiguas de 1.4.0 ("2aqui-liberar") quedan dentro de la raíz
	// que se borra antes de registrar, así que no pueden sobrevivir.
	for _, ext := range archiveExtensions {
		old := menuRoot(ext) + `\shell\2aqui-liberar`
		if !strings.HasPrefix(old, menuLegacyPaths(ext)[0]) {
			t.Errorf("%s: clave antigua fuera de la limpieza", ext)
		}
	}
}

func TestConfirmFirstTimeOnly(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "sub", "ok")
	calls := 0
	ask := func(ans bool) func() bool { return func() bool { calls++; return ans } }

	if confirmFirstTime(marker, ask(false)) || calls != 1 {
		t.Fatal("rechazar no debe continuar")
	}
	if confirmFirstTime(marker, ask(false)) || calls != 2 {
		t.Fatal("tras rechazar debe volver a preguntar")
	}
	if !confirmFirstTime(marker, ask(true)) || calls != 3 {
		t.Fatal("aceptar debe continuar")
	}
	if !confirmFirstTime(marker, ask(false)) || calls != 3 {
		t.Fatal("tras aceptar no debe volver a preguntar")
	}
	// Sin marca posible, pregunta siempre.
	if !confirmFirstTime("", ask(true)) || calls != 4 || !confirmFirstTime("", ask(true)) || calls != 5 {
		t.Fatal("sin marca debe preguntar cada vez")
	}
}
