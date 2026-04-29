//go:build windows

package api

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func pickComposeFile() (string, error) {
	pwsh := `C:\Program Files\PowerShell\7\pwsh.exe`
	if _, err := os.Stat(pwsh); err != nil {
		pwsh = "pwsh"
	}

	script := `
Add-Type -AssemblyName System.Windows.Forms
$dialog = New-Object System.Windows.Forms.OpenFileDialog
$dialog.Title = '选择 wpm compose 文件'
$dialog.Filter = 'YAML files (*.yml;*.yaml)|*.yml;*.yaml|All files (*.*)|*.*'
$dialog.CheckFileExists = $true
$dialog.Multiselect = $false
if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {
  [Console]::Out.Write($dialog.FileName)
}
`
	out, err := exec.Command(pwsh, "-NoProfile", "-STA", "-Command", script).Output()
	if err != nil {
		return "", fmt.Errorf("open file dialog: %w", err)
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", fmt.Errorf("no file selected")
	}
	return path, nil
}
