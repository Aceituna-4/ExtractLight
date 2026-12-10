//go:build !windows

package main

import (
	"fmt"
	"os"
	"time"
)

// Console version, only to test the engine outside Windows.

func prepareUI() {}

func runWithProgress(title string, destructive bool, work func(*Progress) error) error {
	p := &Progress{Destructive: destructive}
	done := make(chan error, 1)
	go func() { done <- work(p) }()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if p.ItemsTotal.Load() > 0 {
				fmt.Printf("  %s  items %d/%d  freed %s\n", p.Status(),
					p.ItemsDone.Load(), p.ItemsTotal.Load(), humanBytes(p.Freed.Load()))
			} else {
				fmt.Printf("  %s  read %s / %s  freed %s\n", p.Status(),
					humanBytes(p.Done.Load()), humanBytes(p.Total.Load()), humanBytes(p.Freed.Load()))
			}
		}
	}
}

func confirmDestructive() bool { return os.Getenv("EF_CONFIRM_DESTRUCTIVE") == "1" }

func pickFolder(title string) (string, bool) {
	d := os.Getenv("EF_DEST")
	return d, d != ""
}
func askPassword(title, msg string) (string, bool) {
	p := os.Getenv("EF_PASS")
	return p, p != ""
}
func collectBatch(mode string, files []string) ([]string, bool) { return files, true }
func showInfo(title, msg string)                                { fmt.Println("[info]", msg) }
func showError(title, msg string)                               { fmt.Println("[error]", msg) }
func showInstallSuccess()                                       { fmt.Println("ExtractLight installed and ready.") }
func showUninstallSuccess()                                     { fmt.Println("ExtractLight uninstalled.") }
func showInstalledHome()                                        { fmt.Println("ExtractLight is already installed.") }

func install() error   { return fmt.Errorf("only available on Windows") }
func uninstall() error { return fmt.Errorf("only available on Windows") }
func installOrUninstallInteractive() {
	fmt.Println("usage: extractlight aqui|carpeta|elegir|aqui-liberar|carpeta-liberar|elegir-liberar file")
}
