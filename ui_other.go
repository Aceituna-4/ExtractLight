//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Console build, only meant to test the engine outside Windows.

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
				fmt.Printf(tr("console.items")+"\n", p.Status(),
					p.ItemsDone.Load(), p.ItemsTotal.Load(), humanBytes(p.Freed.Load()))
			} else {
				fmt.Printf(tr("console.read")+"\n", p.Status(),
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
func showResult(title, heading, body, openDir, details string)  { fmt.Println("[result]", body) }
func openFolder(dir string)                                     {}
func beepDone()                                                 {}
func showOptions()                                              { fmt.Print(loadOptions().String()) }
func askYesNo(title, msg string) bool                           { fmt.Println("[ask]", msg); return os.Getenv("EF_YES") == "1" }
func showInstallSuccess()                                       { fmt.Println(tr("console.installed")) }
func showUninstallSuccess()                                     { fmt.Println(tr("console.uninstalled")) }
func showInstalledHome()                                        { fmt.Println(tr("console.already")) }

func install() error   { return errors.New(tr("err.windows_only")) }
func uninstall() error { return errors.New(tr("err.windows_only")) }
func installOrUninstallInteractive() {
	fmt.Println(tr("console.usage"))
}
