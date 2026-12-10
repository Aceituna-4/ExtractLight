package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

const appName = "ExtractLight"
const appVersion = "1.5.3"

func main() {
	runtime.LockOSThread() // necesario para los cuadros de diálogo de Windows
	prepareUI()            // DPI antes de la primera ventana, incluido el selector de carpetas
	defer func() {
		if r := recover(); r != nil {
			showError(appName, fmt.Sprint("Error interno: ", r))
			os.Exit(1)
		}
	}()

	args := os.Args[1:]
	if len(args) == 0 {
		installOrUninstallInteractive()
		return
	}
	switch args[0] {
	case "instalar":
		if err := install(); err != nil {
			showError(appName, "No se pudo instalar:\n"+err.Error())
			os.Exit(1)
		}
		showInstallSuccess()
	case "desinstalar":
		if err := uninstall(); err != nil {
			showError(appName, "No se pudo desinstalar:\n"+err.Error())
			os.Exit(1)
		}
		showUninstallSuccess()
	default:
		mode, ok := ParseMode(args[0])
		if !ok {
			showError(appName, "Opción desconocida: "+args[0])
			os.Exit(2)
		}
		if len(args) < 2 {
			showError(appName, "Falta la ruta del archivo comprimido.")
			os.Exit(2)
		}
		// Si Explorer lanza un proceso por cada archivo seleccionado, solo uno
		// (el "líder") se queda con todos y los extrae juntos.
		files, leader := collectBatch(mode.ID, args[1:])
		if !leader {
			return
		}
		runExtraction(mode, files)
	}
}

var (
	reLaterPart = regexp.MustCompile(`(?i)^(.*)\.part0*([2-9]|[1-9]\d+)\.rar$`)
	reOldVolume = regexp.MustCompile(`(?i)^(.*)\.[rs]\d\d$`)
)

// firstVolumes pasa a rutas absolutas, quita duplicados y convierte cualquier
// volumen suelto (.part2.rar, .r00...) en el primer volumen de su conjunto.
func firstVolumes(files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		f, _ = filepath.Abs(f)
		base := filepath.Base(f)
		dir := filepath.Dir(f)
		if m := reLaterPart.FindStringSubmatch(base); m != nil {
			for _, cand := range []string{m[1] + ".part1.rar", m[1] + ".part01.rar", m[1] + ".part001.rar"} {
				if _, err := os.Stat(filepath.Join(dir, cand)); err == nil {
					f = filepath.Join(dir, cand)
					break
				}
			}
		} else if m := reOldVolume.FindStringSubmatch(base); m != nil {
			if _, err := os.Stat(filepath.Join(dir, m[1]+".rar")); err == nil {
				f = filepath.Join(dir, m[1]+".rar")
			}
		}
		key := strings.ToLower(f)
		if !seen[key] {
			seen[key] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// job es un archivo comprimido con su contraseña (si la tiene) y su destino.
type job struct{ rar, pass, dest string }

func runExtraction(mode Mode, files []string) {
	rars := firstVolumes(files)
	if len(rars) == 0 {
		return
	}
	first := rars[0]

	// Orden fijo: 1) destino (selector nativo si procede), 2) confirmación si el
	// modo es destructivo. Si el usuario cancela cualquiera de los dos, termina
	// aquí sin haber tocado ningún archivo.
	dests, ok := planDestinations(mode, rars, pickFolder, func() bool {
		return confirmFirstTime(acceptedMarker(), confirmDestructive)
	})
	if !ok {
		return
	}

	// Contraseñas: se piden antes de empezar, y no se toca ningún RAR hasta tenerlas.
	var jobs []job
	var failures []string
	var known []string
	for i, r := range rars {
		pass := ""
		if !strings.EqualFold(filepath.Ext(r), ".rar") {
			jobs = append(jobs, job{r, "", dests[i]})
			continue
		}
		for {
			need, err := CheckPassword(r, pass)
			if err != nil {
				failures = append(failures, filepath.Base(r)+": "+err.Error())
				pass = "\x00skip"
				break
			}
			if !need {
				break
			}
			next := ""
			for _, k := range known { // se prueban primero las contraseñas ya dadas
				if k != pass {
					if n, e := CheckPassword(r, k); e == nil && !n {
						next = k
						break
					}
				}
			}
			if next != "" {
				pass = next
				break
			}
			msg := "Escribe la contraseña de " + filepath.Base(r)
			if pass != "" {
				msg = "Contraseña incorrecta. " + msg
			}
			pw, ok := askPassword(appName, msg)
			if !ok {
				return // cancelado: no se toca nada
			}
			pass = pw
		}
		if pass == "\x00skip" {
			continue
		}
		if pass != "" {
			known = append(known, pass)
		}
		jobs = append(jobs, job{r, pass, dests[i]})
	}

	var cancelled bool
	title := appName + " - " + filepath.Base(first)
	if len(rars) > 1 {
		title = fmt.Sprintf("%s - %d archivos", appName, len(rars))
	}
	runErr := runWithProgress(title, mode.Destructive, func(p *Progress) error {
		var total int64
		for _, j := range jobs {
			total += TotalSize(j.rar)
		}
		p.Total.Store(total)
		for _, j := range jobs {
			p.ItemsTotal.Store(0)
			p.ItemsDone.Store(0)
			p.ItemProgress.Store(0)
			p.ArchiveTotal.Store(0)
			p.ArchiveRemaining.Store(0)
			p.SetStatus("Abriendo " + filepath.Base(j.rar) + "...")
			var extractErr error
			if strings.EqualFold(filepath.Ext(j.rar), ".rar") {
				extractErr = Extract(j.rar, j.dest, j.pass, p)
			} else {
				extractErr = ExtractGeneric(j.rar, j.dest, p)
			}
			if extractErr != nil {
				err := extractErr
				if errors.Is(err, ErrCancelled) {
					cancelled = true
					return err
				}
				failures = append(failures, filepath.Base(j.rar)+": "+err.Error())
			}
		}
		return nil
	})

	if runErr != nil && !errors.Is(runErr, ErrCancelled) {
		failures = append(failures, runErr.Error())
	}
	switch {
	case cancelled:
		if mode.Destructive {
			showError(appName, "Extracción cancelada. El original puede haber quedado parcialmente consumido.")
		} else {
			showError(appName, "Extracción cancelada.")
		}
	case len(failures) > 0:
		msg := "Hubo errores:\n" + strings.Join(failures, "\n")
		if mode.Destructive {
			msg += "\n\nEl original puede haber quedado parcialmente consumido."
		} else {
			msg += "\n\nEl archivo original se ha conservado."
		}
		showError(appName, msg)
	default:
		msg := "Extracción completada. Archivos en:\n" + describeDests(mode, jobs)
		if mode.Destructive {
			msg += "\n\nEl espacio del archivo original se ha liberado."
		}
		showInfo(appName, msg)
	}
}

func humanBytes(n int64) string {
	const u = 1024.0
	f := float64(n)
	switch {
	case f >= u*u*u*u:
		return fmt.Sprintf("%.1f TB", f/(u*u*u*u))
	case f >= u*u*u:
		return fmt.Sprintf("%.1f GB", f/(u*u*u))
	case f >= u*u:
		return fmt.Sprintf("%.1f MB", f/(u*u))
	case f >= u:
		return fmt.Sprintf("%.1f KB", f/u)
	}
	return fmt.Sprintf("%d B", n)
}

// describeDests resume dónde quedó lo extraído para el mensaje final.
func describeDests(mode Mode, jobs []job) string {
	if len(jobs) == 0 {
		return ""
	}
	if len(jobs) == 1 || mode.Dest == DestChoose {
		return jobs[0].dest
	}
	var b strings.Builder
	for i, j := range jobs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(j.dest)
	}
	return b.String()
}
