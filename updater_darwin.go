//go:build darwin

package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func unzipArchive(srcZip, destDir string) error {
	r, err := zip.OpenReader(srcZip)
	if err != nil {
		return err
	}
	defer r.Close()

	_ = os.MkdirAll(destDir, 0755)

	cleanDest := filepath.Clean(destDir)
	for _, f := range r.File {
		targetPath := filepath.Join(destDir, f.Name)
		cleanTarget := filepath.Clean(targetPath)
		if !strings.HasPrefix(cleanTarget, cleanDest+string(os.PathSeparator)) && cleanTarget != cleanDest {
			continue
		}

		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(targetPath, f.Mode())
			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return err
		}

		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symbolic link in update")
		}

		outFile, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			outFile.Close()
			return err
		}

		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return err
		}

		// Ensure executables inside macOS bundle have executable permissions
		if strings.Contains(targetPath, "Contents/MacOS/") {
			_ = os.Chmod(targetPath, 0755)
		}
	}
	return nil
}

func applyUpdateDarwin(zipPath string) error {
	appBundle := getAppBundlePath()
	if appBundle == "" {
		return fmt.Errorf("unable to determine app bundle path")
	}

	extractDir, err := os.MkdirTemp("", "whatsapp-update-*")
	if err != nil {
		return err
	}
	started := false
	defer func() {
		if !started {
			os.RemoveAll(extractDir)
		}
	}()
	if err := unzipArchive(zipPath, extractDir); err != nil {
		return fmt.Errorf("unzip failed: %w", err)
	}

	// Look for WhatsApp Desk.app inside extracted dir
	newAppPath := filepath.Join(extractDir, "WhatsApp Desk.app")
	if _, err := os.Stat(newAppPath); err != nil {
		newAppPath = filepath.Join(extractDir, "WhatsApp Desktop Light.app")
	}
	if _, err := os.Stat(newAppPath); err != nil {
		newAppPath = filepath.Join(extractDir, "WhatsApp.app")
	}
	if _, err := os.Stat(newAppPath); err != nil {
		return fmt.Errorf("expected WhatsApp bundle missing")
	}
	if err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", newAppPath).Run(); err != nil {
		return fmt.Errorf("invalid update signature: %w", err)
	}
	identifier, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", filepath.Join(newAppPath, "Contents", "Info.plist")).Output()
	if err != nil || strings.TrimSpace(string(identifier)) != "com.whatsapp.desk" {
		return fmt.Errorf("unexpected update bundle identifier")
	}

	// Use a script with positional arguments instead of interpolating paths into
	// shell source. App paths can contain spaces, quotes, $, or other shell
	// metacharacters, and updates must not turn those paths into commands.
	scriptPath := filepath.Join(extractDir, fmt.Sprintf("whatsapp_update_%d.sh", os.Getpid()))
	logPath := filepath.Join(os.TempDir(), "WhatsAppDesk-update.log")
	script := `#!/bin/sh
set -eu
old_app="$1"
new_app="$2"
extract_dir="$3"
zip_path="$4"
log_path="$5"
script_path="$6"
app_pid="$7"
backup_path="${old_app}.old.$$"
trap 'rm -f "$script_path"' EXIT
{
  # Wait for the app to actually exit before touching its bundle. This used to
  # be a fixed "sleep 1", which raced the app's own teardown: the bundle could
  # be moved and replaced while WebKit still had its website data store open,
  # and a session written through that window comes back as "a database error
  # occurred on your browser ... please relink your device" (issue #74).
  # Bounded to ~30 s so a stuck process cannot block the update forever.
  waited=0
  while [ "$waited" -lt 300 ] && kill -0 "$app_pid" 2>/dev/null; do
    sleep 0.1
    waited=$((waited + 1))
  done
  if kill -0 "$app_pid" 2>/dev/null; then
    echo "Update cancelled: application is still running"
    exit 1
  fi
  mv "$old_app" "$backup_path"
  if ! /usr/bin/ditto "$new_app" "$old_app"; then
    rm -rf "$old_app"
    mv "$backup_path" "$old_app"
    echo "WhatsApp Desk update failed while copying the new app." > "$log_path"
    exit 1
  fi
  if ! /usr/bin/open "$old_app"; then
    mv "$old_app" "$extract_dir/failed.app"
    mv "$backup_path" "$old_app"
    /usr/bin/open "$old_app"
    exit 1
  fi
  rm -rf "$backup_path" "$extract_dir" "$zip_path"
} >> "$log_path" 2>&1
`
	if err := os.WriteFile(scriptPath, []byte(script), 0700); err != nil {
		return fmt.Errorf("failed to prepare update helper: %w", err)
	}

	cmd := exec.Command("/bin/sh", scriptPath, appBundle, newAppPath, extractDir, zipPath, logPath, scriptPath, fmt.Sprintf("%d", os.Getpid()))
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("failed to start restart script: %w", err)
	}

	started = true
	// Quit through AppKit rather than killing the process outright. An abrupt
	// exit skips WebKit's teardown, and the helper above now waits for this PID
	// to disappear, so a clean quit both lets the session store close in order
	// and tells the helper when it is safe to swap the bundle.
	cacheDebugLog("update: helper started; requesting a clean quit (pid=%d)", os.Getpid())
	requestAppTerminate()
	return nil
}

func applyUpdate(downloadedFile string) error {
	return applyUpdateDarwin(downloadedFile)
}
