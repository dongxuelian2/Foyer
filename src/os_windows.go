package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func launch(file string, a []string) error {
	p := exec.Command(file, a...)
	if e := p.Start(); e != nil {
		return e
	}
	return p.Process.Release()
}
func sys(p string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", p) }
func show(address string) error {
	return launch(sys("rundll32.exe"), []string{"url.dll,FileProtocolHandler", address})
}
func pick(mode string) (string, error) {
	cmd := `[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false);Add-Type -AssemblyName System.Windows.Forms;[Windows.Forms.Application]::EnableVisualStyles();$o=New-Object Windows.Forms.Form;$o.TopMost=$true;$o.ShowInTaskbar=$false;`
	if mode == "folder" || mode == "dir" {
		cmd += `$f=New-Object Windows.Forms.FolderBrowserDialog;if($f.ShowDialog($o) -eq 'OK'){[Console]::Write($f.SelectedPath)}`
	} else {
		filter := map[string]string{"player": "PotPlayer|PotPlayerMini64.exe;PotPlayerMini.exe;PotPlayer.exe", "sub": "Subtitles|*.srt;*.ass;*.ssa;*.vtt", "file": "Video|*.mp4;*.mkv;*.avi;*.mov;*.webm;*.m4v;*.ts;*.m2ts;*.wmv;*.flv;*.mpg;*.mpeg;*.ogv"}[mode]
		cmd += `$f=New-Object Windows.Forms.OpenFileDialog;$f.Filter='` + filter + `';if($f.ShowDialog($o) -eq 'OK'){[Console]::Write($f.FileName)}`
	}
	p := exec.Command(sys("WindowsPowerShell/v1.0/powershell.exe"), "-NoProfile", "-Sta", "-NonInteractive", "-Command", cmd)
	p.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := p.Output()
	return strings.TrimSpace(string(b)), e
}
func alert(s string) {
	t, _ := syscall.UTF16PtrFromString(s)
	n, _ := syscall.UTF16PtrFromString("映前 Foyer")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(n)), 16)
}
