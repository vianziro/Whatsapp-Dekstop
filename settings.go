package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var downloadFileMu sync.Mutex

type chunkedDownload struct {
	file     *os.File
	path     string
	filename string
	size     int64
}

var chunkedDownloads = struct {
	sync.Mutex
	items map[string]*chunkedDownload
}{items: make(map[string]*chunkedDownload)}

const maxDownloadChunkBytes = 512 << 10

// beginChunkedDownload creates a temporary staging file. The bridge sends only
// bounded base64 chunks, so large attachments never need to coexist in JS and
// Go memory as complete copies.
func beginChunkedDownload(id, filename string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	filename = sanitizeDownloadFilename(filepath.Base(filepath.Clean(filename)))
	f, err := os.CreateTemp("", "whatsapp-download-*.part")
	if err != nil {
		recordDownloadIssue(fmt.Sprintf("could not create temporary download: %v", err))
		return false
	}
	chunkedDownloads.Lock()
	defer chunkedDownloads.Unlock()
	if len(chunkedDownloads.items) >= 8 {
		f.Close()
		os.Remove(f.Name())
		return false
	}
	if _, exists := chunkedDownloads.items[id]; exists {
		f.Close()
		os.Remove(f.Name())
		return false
	}
	chunkedDownloads.items[id] = &chunkedDownload{file: f, path: f.Name(), filename: filename}
	return true
}

func appendDownloadChunk(id, encoded string) bool {
	if len(encoded) > base64.StdEncoding.EncodedLen(maxDownloadChunkBytes) {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > maxDownloadChunkBytes {
		return false
	}
	chunkedDownloads.Lock()
	defer chunkedDownloads.Unlock()
	d := chunkedDownloads.items[id]
	if d == nil || d.size+int64(len(data)) > maxAttachmentBytes {
		return false
	}
	if _, err := d.file.Write(data); err != nil {
		return false
	}
	d.size += int64(len(data))
	return true
}

func abortChunkedDownload(id string) {
	chunkedDownloads.Lock()
	d := chunkedDownloads.items[id]
	delete(chunkedDownloads.items, id)
	chunkedDownloads.Unlock()
	if d != nil {
		_ = d.file.Close()
		_ = os.Remove(d.path)
	}
}

func finishChunkedDownload(id string) string {
	chunkedDownloads.Lock()
	d := chunkedDownloads.items[id]
	delete(chunkedDownloads.items, id)
	chunkedDownloads.Unlock()
	if d == nil {
		recordDownloadIssue("download session expired or was not found")
		return ""
	}
	defer os.Remove(d.path)
	if err := d.file.Sync(); err != nil {
		_ = d.file.Close()
		recordDownloadIssue(fmt.Sprintf("could not flush temporary download: %v", err))
		return ""
	}
	if err := d.file.Close(); err != nil {
		recordDownloadIssue(fmt.Sprintf("could not close temporary download: %v", err))
		return ""
	}
	if d.size == 0 {
		recordDownloadIssue("download was empty; refusing to save a 0-byte file")
		return ""
	}
	settings := loadSettings()
	dir := settings.DownloadDir
	if settings.OrganizeByMonth {
		dir = filepath.Join(dir, time.Now().Format("2006-01"))
	}
	path, err := moveChunkedDownload(d.path, dir, d.filename)
	if err != nil {
		fallback := getDefaultDownloadDir()
		if settings.OrganizeByMonth {
			fallback = filepath.Join(fallback, time.Now().Format("2006-01"))
		}
		if filepath.Clean(fallback) != filepath.Clean(dir) {
			path, err = moveChunkedDownload(d.path, fallback, d.filename)
			if err == nil {
				recordDownloadIssue(fmt.Sprintf("saved to %s because configured folder could not be used", fallback))
				return path
			}
		}
		recordDownloadIssue(fmt.Sprintf("failed to save download: %v", err))
		return ""
	}
	recordDownloadIssue("")
	return path
}

func moveChunkedDownload(source, targetDir, filename string) (string, error) {
	if err := validateDownloadDir(targetDir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", err
	}
	filename = sanitizeDownloadFilename(filename)
	sourceFile, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer sourceFile.Close()
	info, err := sourceFile.Stat()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, sourceFile); err != nil {
		return "", err
	}
	var expected [sha256.Size]byte
	copy(expected[:], h.Sum(nil))
	if _, err := sourceFile.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	for n := 0; ; n++ {
		name := filename
		if n > 0 {
			name = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		target := filepath.Join(targetDir, name)
		if existing, err := os.Open(target); err == nil {
			st, statErr := existing.Stat()
			existingHash := sha256.New()
			_, hashErr := io.Copy(existingHash, existing)
			existing.Close()
			if statErr == nil && hashErr == nil && !st.IsDir() && st.Size() == info.Size() && bytes.Equal(existingHash.Sum(nil), expected[:]) {
				return target, nil
			}
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err := sourceFile.Seek(0, io.SeekStart); err != nil {
			out.Close()
			_ = os.Remove(target)
			return "", err
		}
		_, copyErr := io.Copy(out, sourceFile)
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(target)
			if copyErr != nil {
				return "", copyErr
			}
			return "", closeErr
		}
		return target, nil
	}
}

// downloadIssue records why the most recent attachment save did not go exactly
// as asked. The page used to be told only "it failed" (an empty path), which is
// how #68 became unreportable: the user saw "Failed to save file." with nothing
// to act on and no way to say what went wrong. The reason now travels back with
// the result and is shown in the toast.
var (
	downloadIssueMu sync.Mutex
	downloadIssue   string
)

// recordDownloadIssue stores the note for the most recent save. An empty string
// means the save went to the configured folder with nothing to report.
func recordDownloadIssue(msg string) {
	downloadIssueMu.Lock()
	downloadIssue = msg
	downloadIssueMu.Unlock()
}

// getLastDownloadIssue reports why the most recent save did not go exactly as
// asked: the error when it failed outright, or a note when it had to fall back
// to the default folder. Empty means it went to the configured folder.
func getLastDownloadIssue() string {
	downloadIssueMu.Lock()
	defer downloadIssueMu.Unlock()
	return downloadIssue
}

type AppSettings struct {
	DownloadDir           string `json:"download_dir"`
	NotifyOnDownload      bool   `json:"notify_on_download"`
	MuteNotificationSound bool   `json:"mute_notification_sound"`
	HideNotificationText  bool   `json:"hide_notification_text"`
	NotificationsEnabled  bool   `json:"notifications_enabled"`
	Theme                 string `json:"theme"` // "dark", "light", "system"
	OrganizeByMonth       bool   `json:"organize_by_month"`
	SpellCheckEnabled     bool   `json:"spell_check_enabled"`
	SpellCheckLang        string `json:"spell_check_lang"`
	BlurAvatars           bool   `json:"blur_avatars"`
	// Empty on older installs. The old default true now maps to balanced.
	VisualMode       string `json:"visual_mode,omitempty"`
	MemoryMode       string `json:"memory_mode,omitempty"`
	IdleMemoryReload bool   `json:"idle_memory_reload"`
	// Proxy routes all WhatsApp traffic through a SOCKS5 or HTTP proxy
	// ("socks5://host:port" / "http://host:port"); empty means direct. It is
	// applied when the web engine starts, so a change needs a restart (#84).
	Proxy string `json:"proxy,omitempty"`
	// LastCrashNotified is the unix time of the crash log last surfaced to
	// the user via the issue reporter, so the startup nudge fires once.
	LastCrashNotified int64 `json:"last_crash_notified"`
}

func getDefaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "Downloads", "WhatsApp Downloads")
}

func getSettingsFilePath() string {
	var baseDir string
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		baseDir = filepath.Join(home, "Library", "Application Support", "WhatsAppDesk")
	} else {
		configDir, err := os.UserConfigDir()
		if err != nil {
			configDir = os.Getenv("APPDATA")
			if configDir == "" {
				configDir = "."
			}
		}
		baseDir = filepath.Join(configDir, "WhatsAppDesk")
	}
	_ = os.MkdirAll(baseDir, 0755)
	return filepath.Join(baseDir, "settings.json")
}

func loadSettings() *AppSettings {
	s := &AppSettings{
		DownloadDir:          getDefaultDownloadDir(),
		NotifyOnDownload:     true,
		NotificationsEnabled: true,
		Theme:                "dark",
		SpellCheckEnabled:    true,
		SpellCheckLang:       "auto",
		// Legacy false records an explicit opt-out.
		IdleMemoryReload: true,
	}
	data, err := os.ReadFile(getSettingsFilePath())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, s)
	if strings.TrimSpace(s.DownloadDir) == "" {
		s.DownloadDir = getDefaultDownloadDir()
	}
	// A tampered or misguided settings.json must never turn the download
	// folder into a persistence primitive (e.g. ~/.config/autostart): fall
	// back to the default instead of writing attacker-controlled bytes there.
	if err := validateDownloadDir(s.DownloadDir); err != nil {
		s.DownloadDir = getDefaultDownloadDir()
	}
	if strings.TrimSpace(s.Theme) == "" {
		s.Theme = "dark"
	}
	if s.SpellCheckLang == "" {
		s.SpellCheckLang = "auto"
	}
	return s
}

func saveSettings(s *AppSettings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(getSettingsFilePath(), data, 0644)
}

func getNotificationsEnabled() bool {
	return loadSettings().NotificationsEnabled
}

func setNotificationsEnabled(enabled bool) bool {
	s := loadSettings()
	s.NotificationsEnabled = enabled
	if saveSettings(s) != nil {
		return getNotificationsEnabled()
	}
	return s.NotificationsEnabled
}

func memoryMode(s *AppSettings) string {
	switch s.MemoryMode {
	case "performance", "balanced", "saver":
		return s.MemoryMode
	}
	if !s.IdleMemoryReload {
		return "performance"
	}
	return "balanced"
}

func setMemoryMode(mode string) string {
	s := loadSettings()
	switch mode {
	case "performance", "balanced", "saver":
		s.MemoryMode = mode
		s.IdleMemoryReload = mode == "saver"
		if saveSettings(s) != nil {
			return memoryMode(loadSettings())
		}
	}
	return memoryMode(s)
}

func getIdleMemoryReload() bool {
	return memoryMode(loadSettings()) == "saver"
}

func saveTheme(theme string) string {
	if theme != "dark" && theme != "light" && theme != "system" {
		theme = "dark"
	}
	s := loadSettings()
	s.Theme = theme
	_ = saveSettings(s)
	return s.Theme
}

func getUniqueFilePath(dir, filename string) string {
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	if base == "" {
		base = "download"
	}
	target := filepath.Join(dir, filename)
	counter := 1
	for {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			return target
		}
		target = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, counter, ext))
		counter++
	}
}

// saveDownloadedFile writes an attachment into the configured download folder
// and returns the path it landed on.
//
// When that folder cannot be used — it was deleted, it sits on a drive that is
// no longer mounted, or Windows' Controlled Folder Access refuses the write —
// the default folder is tried before giving up. Failing outright left the user
// with "Failed to save file." and no way forward (#68).
func saveDownloadedFile(filename, dataURI string) (string, error) {
	settings := loadSettings()
	dir := settings.DownloadDir
	// Monthly organization keeps the downloads folder browsable over time;
	// saveDownloadedFileToDir creates the subfolder on demand.
	if settings.OrganizeByMonth {
		dir = filepath.Join(dir, time.Now().Format("2006-01"))
	}
	path, err := saveDownloadedFileToDir(dir, filename, dataURI)
	if err == nil {
		recordDownloadIssue("")
		return path, nil
	}

	fallback := getDefaultDownloadDir()
	if settings.OrganizeByMonth {
		fallback = filepath.Join(fallback, time.Now().Format("2006-01"))
	}
	if fallback == dir {
		// The configured folder already is the default, so there is nowhere
		// better to try. Report the reason and let the page say so.
		recordDownloadIssue(err.Error())
		return "", err
	}

	path, fallbackErr := saveDownloadedFileToDir(fallback, filename, dataURI)
	if fallbackErr != nil {
		recordDownloadIssue(err.Error())
		return "", err
	}
	// The file is on disk, just not where it was asked to go. That is a notice
	// rather than a failure, but it must still be visible: silently writing to
	// a different folder than the one the user chose would be worse than the
	// original failure.
	recordDownloadIssue(fmt.Sprintf("saved to %s because %s could not be used (%v)",
		fallback, settings.DownloadDir, err))
	return path, nil
}

// setOrganizeByMonth persists the monthly-organization preference and returns
// the effective value.
func setOrganizeByMonth(on bool) bool {
	s := loadSettings()
	s.OrganizeByMonth = on
	_ = saveSettings(s)
	return s.OrganizeByMonth
}

func getSpellCheckEnabled() bool {
	return loadSettings().SpellCheckEnabled
}

func setSpellCheckEnabled(on bool) bool {
	s := loadSettings()
	s.SpellCheckEnabled = on
	_ = saveSettings(s)
	return s.SpellCheckEnabled
}

func getSpellCheckLang() string {
	return loadSettings().SpellCheckLang
}

func setSpellCheckLang(lang string) string {
	s := loadSettings()
	s.SpellCheckLang = lang
	_ = saveSettings(s)
	return s.SpellCheckLang
}

func getBlurAvatars() bool {
	return loadSettings().BlurAvatars
}

func setBlurAvatars(on bool) bool {
	s := loadSettings()
	s.BlurAvatars = on
	_ = saveSettings(s)
	return s.BlurAvatars
}

// findDownloadedFile reports the first regular file matching filename anywhere
// the saver could have placed it: directly in the downloads folder, or inside
// any YYYY-MM subfolder created by monthly organization. It intentionally does
// not depend on the current preference value so existing files remain usable.
func findDownloadedFile(filename string) string {
	name := filepath.Base(strings.TrimSpace(filename))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return ""
	}
	s := loadSettings()
	dir := s.DownloadDir
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
		return filepath.Join(dir, name)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() || len(e.Name()) != 7 || e.Name()[4] != '-' {
			continue
		}
		candidate := filepath.Join(dir, e.Name(), name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// fileExistsInDownloadDir reports whether filename exists anywhere the saver
// could have placed it. The badge layer uses this, so it must not depend on
// the current preference value.
func fileExistsInDownloadDir(filename string) bool {
	return findDownloadedFile(filename) != ""
}

// blockedDownloadDirPrefixes lists locations a download folder must never
// point at. The autostart/systemd entries would turn every saved attachment
// into a persistence primitive; the system entries can never be a legitimate
// user download folder and are rejected with a clear error instead of a
// confusing MkdirAll failure.
func blockedDownloadDirPrefixes() []string {
	// NOTE: /root is deliberately NOT blanket-blocked. When the app runs as
	// root, HOME=/root and the default download folder lives under it; the
	// autostart/systemd locations there are still covered by the home-based
	// entries below. A non-root user pointing at /root/... fails on
	// filesystem permissions anyway.
	prefixes := []string{"/dev", "/proc", "/sys", "/etc", "/bin", "/sbin", "/usr", "/boot"}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		home = filepath.Clean(home)
		prefixes = append(prefixes,
			filepath.Join(home, ".config", "autostart"),
			filepath.Join(home, ".local", "share", "applications"),
			filepath.Join(home, ".config", "systemd"),
			filepath.Join(home, ".local", "share", "systemd"),
			filepath.Join(home, ".config", "environment.d"),
		)
	}
	return prefixes
}

// resolveForValidation returns the canonical form of dir, resolving symlinks
// even when the final target does not exist yet. filepath.EvalSymlinks alone
// cannot do that: a dangling link (e.g. ~/my-downloads -> ~/.config/autostart
// before autostart exists) would fail to resolve and slip past the blocklist,
// while MkdirAll later follows the link and creates the sensitive directory.
func resolveForValidation(dir string) string {
	abs := filepath.Clean(dir)
	for i := 0; i < 16; i++ {
		// Longest prefix that exists. Lstat (not Stat) is deliberate: it
		// reports the link itself instead of following it.
		existing := abs
		for {
			if _, err := os.Lstat(existing); err == nil {
				break
			}
			parent := filepath.Dir(existing)
			if parent == existing {
				return abs
			}
			existing = parent
		}
		st, err := os.Lstat(existing)
		if err != nil {
			return abs
		}
		// existing was derived from abs by stripping tail components, so the
		// remainder is "" or starts with a separator.
		rest := strings.TrimPrefix(abs, existing)
		if st.Mode()&os.ModeSymlink == 0 {
			if resolved, err := filepath.EvalSymlinks(existing); err == nil {
				abs = filepath.Clean(filepath.Join(resolved, rest))
			}
			return abs
		}
		target, err := os.Readlink(existing)
		if err != nil {
			return abs
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(existing), target)
		}
		abs = filepath.Clean(filepath.Join(target, rest))
	}
	return abs
}

// validateDownloadDir rejects empty paths, paths escaping to sensitive system
// or autostart locations (including via symlinks, even dangling ones), and
// paths that exist but are not directories. It does not create anything.
func validateDownloadDir(dir string) error {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return fmt.Errorf("download directory is empty")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return fmt.Errorf("invalid download directory: %w", err)
	}
	abs = resolveForValidation(abs)
	for _, blocked := range blockedDownloadDirPrefixes() {
		// Resolve the blocklist entry the same way as the candidate. On macOS
		// /etc and /var are symlinks into /private, so comparing a resolved
		// candidate against an unresolved entry never matches and the whole
		// check silently no-ops (validateDownloadDir("/etc") returned nil).
		blocked = resolveForValidation(filepath.Clean(blocked))
		if abs == blocked || strings.HasPrefix(abs, blocked+string(os.PathSeparator)) {
			return fmt.Errorf("download directory must not point at %s", blocked)
		}
	}
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		return fmt.Errorf("download directory is not a directory: %s", trimmed)
	}
	return nil
}

// pathWithinDir reports whether absPath equals dir or lives inside it.
// Both arguments must already be absolute and clean.
func pathWithinDir(absPath, dir string) bool {
	return absPath == dir || strings.HasPrefix(absPath, dir+string(os.PathSeparator))
}

// isAllowedOpenPath jails the open-file bridge to the user's download folder
// (including monthly subfolders) and the internal preview temp dir, so page
// JavaScript cannot ask the native side to open arbitrary files such as
// /etc/passwd with the default application.
func isAllowedOpenPath(filePath string) bool {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return false
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return false
	}
	abs = resolveForValidation(abs)
	if dl := strings.TrimSpace(loadSettings().DownloadDir); dl != "" {
		if dlAbs, err := filepath.Abs(dl); err == nil {
			dlAbs = resolveForValidation(dlAbs)
			if pathWithinDir(abs, dlAbs) {
				return true
			}
		}
	}
	previewDir := filepath.Join(os.TempDir(), "WhatsAppDeskPreview")
	if prevAbs, err := filepath.Abs(previewDir); err == nil {
		// Resolve prevAbs too: os.TempDir() is /var/... on macOS, which
		// resolves to /private/var/..., so an unresolved prefix can never
		// match the already-resolved candidate and preview files would always
		// be refused.
		if pathWithinDir(abs, resolveForValidation(prevAbs)) {
			return true
		}
	}
	return false
}

// maxAttachmentBytes bounds a single saved attachment after base64
// decoding. The bridge design buffers the whole file in RAM (JS string +
// Go string + decoded bytes ≈ 2.7x), so an unbounded payload is an instant
// OOM; 1 GB is far above legitimate chat attachments while keeping worst-
// case memory use survivable on a desktop.
var maxAttachmentBytes int64 = 1 << 30

// windowsReservedNames are the device names Windows refuses to create as
// ordinary files. The check is on the stem, so "CON.txt" is caught too.
var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// sanitizeDownloadFilename turns a chat attachment name into one the host
// filesystem will actually accept.
//
// The name comes from the chat, so it is attacker-controlled, and it used to
// reach os.OpenFile with nothing removed but the path separators. Windows
// rejects < > : " | ? * outright with ERROR_INVALID_NAME, so an attachment such
// as "Rapat 12:30.pdf" could never be saved there — the save failed, the toast
// said only "Failed to save file.", and nothing recorded why (#68). A name
// ending in a dot or space is silently renamed by Windows, and the reserved
// device names cannot be created at all.
//
// The rules are applied on every platform rather than only on Windows, so the
// same chat attachment is saved under the same name wherever the app runs.
func sanitizeDownloadFilename(filename string) string {
	illegal := func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '_'
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}

	// Split the extension off first: the trailing-dot/space trim must not eat
	// it, and the reserved-name check applies to the stem. The extension is
	// trimmed too — filepath.Ext("laporan..") is "." , and re-appending that
	// would hand Windows back the trailing dot it silently strips.
	ext := strings.Map(illegal, filepath.Ext(filename))
	ext = strings.TrimRight(ext, ". ")
	stem := strings.Map(illegal, strings.TrimSuffix(filename, filepath.Ext(filename)))
	stem = strings.TrimRight(stem, ". ")
	if stem == "" {
		stem = "download"
	}
	if windowsReservedNames[strings.ToUpper(stem)] {
		stem = "_" + stem
	}

	// A single path component is capped at 255 UTF-16 units on NTFS. Leave room
	// for the " (12)" a duplicate save would append, and keep the extension so
	// the file still opens in the right application.
	const maxNameRunes = 200
	stemRunes := []rune(stem)
	extRunes := []rune(ext)
	if room := maxNameRunes - len(extRunes); room < 1 {
		stemRunes = nil
	} else if len(stemRunes) > room {
		stemRunes = stemRunes[:room]
	}
	name := string(stemRunes) + ext
	if rs := []rune(name); len(rs) > maxNameRunes {
		name = string(rs[:maxNameRunes])
	}
	if name == "" {
		name = "download"
	}
	return name
}

func saveDownloadedFileToDir(targetDir, filename, dataURI string) (string, error) {
	// Validate before MkdirAll so a hostile settings.json can never cause a
	// sensitive directory (e.g. ~/.config/autostart) to be created/populated.
	if err := validateDownloadDir(targetDir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create target directory: %w", err)
	}

	// The name is chat-controlled: strip any path the sender embedded, then
	// make it a name the host filesystem will accept.
	filename = sanitizeDownloadFilename(filepath.Base(filepath.Clean(filename)))

	// Reject oversized payloads BEFORE decoding: base64 expands ~4/3, so
	// checking the encoded length avoids the transient 2x memory spike of a
	// decode-then-check.
	payload := dataURI
	if idx := strings.Index(dataURI, ";base64,"); idx != -1 {
		payload = dataURI[idx+8:]
	}
	if int64(len(payload))*3/4 > maxAttachmentBytes {
		return "", fmt.Errorf("attachment rejected: size exceeds %d-byte limit", maxAttachmentBytes)
	}

	// Extract and decode base64 payload
	var rawBytes []byte
	var err error
	idx := strings.Index(dataURI, ";base64,")
	if idx != -1 {
		rawBytes, err = base64.StdEncoding.DecodeString(dataURI[idx+8:])
	} else {
		rawBytes, err = base64.StdEncoding.DecodeString(dataURI)
	}
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}

	return saveDownloadedBytesToDir(targetDir, filename, rawBytes)
}

func fileMatchesBytes(path string, expected []byte, expectedHash [sha256.Size]byte) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() != int64(len(expected)) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return bytes.Equal(h.Sum(nil), expectedHash[:])
}

func saveDownloadedBytesToDir(targetDir, filename string, rawBytes []byte) (string, error) {
	downloadFileMu.Lock()
	defer downloadFileMu.Unlock()

	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	if base == "" {
		base = "download"
	}
	expectedHash := sha256.Sum256(rawBytes)

	for counter := 0; ; counter++ {
		candidateName := filename
		if counter > 0 {
			candidateName = fmt.Sprintf("%s (%d)%s", base, counter, ext)
		}
		targetPath := filepath.Join(targetDir, candidateName)

		if fileMatchesBytes(targetPath, rawBytes, expectedHash) {
			return targetPath, nil
		}

		out, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to create download: %w", err)
		}

		_, copyErr := io.Copy(out, bytes.NewReader(rawBytes))
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(targetPath)
			if copyErr != nil {
				return "", fmt.Errorf("failed to save file: %w", copyErr)
			}
			return "", fmt.Errorf("failed to close saved file: %w", closeErr)
		}
		return targetPath, nil
	}
}

func openFolderInFileManager(folderPath string) error {
	if _, err := os.Stat(folderPath); os.IsNotExist(err) {
		_ = os.MkdirAll(folderPath, 0755)
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", folderPath).Start()
	} else if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", folderPath).Start()
	} else if runtime.GOOS == "linux" {
		return exec.Command("xdg-open", folderPath).Start()
	}
	return nil
}

func previewDocument(filename, dataURI string) (string, error) {
	tempDir := filepath.Join(os.TempDir(), "WhatsAppDeskPreview")
	_ = os.MkdirAll(tempDir, 0755)

	targetPath, err := saveDownloadedFileToDir(tempDir, filename, dataURI)
	if err != nil {
		return "", err
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", targetPath)
	case "windows":
		// rundll32 is a GUI-subsystem binary, so unlike "cmd /c start" it never
		// flashes a console window when opening the previewed file.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetPath)
	default:
		cmd = exec.Command("xdg-open", targetPath)
	}
	if cmd != nil {
		_ = cmd.Start()
	}
	return targetPath, nil
}

func openFileInDefaultApp(filePath string) bool {
	if filePath == "" {
		return false
	}
	// Jail: the path arrives via the JS bridge, so only files inside the
	// download folder or the internal preview dir may be opened.
	if !isAllowedOpenPath(filePath) {
		return false
	}
	if _, err := os.Stat(filePath); err != nil {
		return false
	}
	// A received attachment can be a program (#87): "invoice.pdf.exe", a
	// .command script, an .app bundle. The bridge is reachable from any script
	// on web.whatsapp.com, so it must never be a way to RUN one. Show it in
	// the file manager instead; the user can still open it deliberately.
	if isExecutableAttachment(filePath) {
		cacheDebugLog("open: refusing to launch executable attachment %q; revealing it instead", filepath.Base(filePath))
		revealInFileManager(filePath)
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", filePath)
	case "windows":
		// rundll32 avoids the console flash of "cmd /c start" (GUI subsystem).
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", filePath)
	default:
		cmd = exec.Command("xdg-open", filePath)
	}
	if cmd != nil {
		_ = cmd.Start()
		return true
	}
	return false
}

// executableAttachmentExts are file types that run code when "opened" on
// macOS or Windows (plus the common Linux ones). Lowercase, with the dot.
var executableAttachmentExts = map[string]bool{
	// Windows
	".exe": true, ".com": true, ".bat": true, ".cmd": true, ".msi": true, ".msp": true,
	".scr": true, ".pif": true, ".cpl": true, ".hta": true, ".js": true, ".jse": true,
	".vbs": true, ".vbe": true, ".wsf": true, ".wsh": true, ".ps1": true, ".psm1": true,
	".lnk": true, ".url": true, ".reg": true, ".appref-ms": true, ".msc": true, ".jar": true,
	// Windows: help/script components, app packages, shell and Office add-in
	// launchers; plus Java Web Start and macOS Automator/System Settings panes.
	".chm": true, ".sct": true, ".wsc": true, ".ws": true, ".vb": true, ".msix": true,
	".msixbundle": true, ".appx": true, ".appxbundle": true, ".appinstaller": true,
	".application": true, ".gadget": true, ".diagcab": true, ".settingcontent-ms": true,
	".library-ms": true, ".search-ms": true, ".scf": true, ".iqy": true, ".xll": true,
	".ps1xml": true, ".psd1": true, ".jnlp": true, ".action": true, ".prefpane": true,
	// macOS
	".app": true, ".command": true, ".tool": true, ".pkg": true, ".mpkg": true,
	".workflow": true, ".scpt": true, ".scptd": true, ".applescript": true, ".terminal": true,
	".webloc": true, ".inetloc": true, ".fileloc": true,
	// Shells / interpreters / Linux launchers
	".sh": true, ".bash": true, ".zsh": true, ".csh": true, ".ksh": true, ".fish": true,
	".py": true, ".pl": true, ".rb": true, ".desktop": true, ".run": true, ".appimage": true,
}

// isExecutableAttachment reports whether opening path would run code. Windows
// ignores trailing dots and spaces ("evil.exe." runs evil.exe), so those are
// trimmed before the extension is read.
func isExecutableAttachment(path string) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(path), ". /\\")
	return executableAttachmentExts[strings.ToLower(filepath.Ext(trimmed))]
}

// revealInFileManager shows path in Finder / Explorer / the file manager
// without opening it.
func revealInFileManager(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer", filepath.Dir(path))
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	_ = cmd.Start()
}

// isSafeExternalURL gates openExternalLink, which any script on the page can
// call (#87). Only absolute http(s) URLs with a host are handed to the OS:
// no other schemes (file:, javascript:, custom app protocols that could
// launch local handlers), no credentials, and no whitespace or control
// characters that a shell-out (rundll32 / open / xdg-open) could misread.
func isSafeExternalURL(raw string) bool {
	if raw == "" || len(raw) > 8192 {
		return false
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if u.Host == "" || u.User != nil || u.Opaque != "" {
		return false
	}
	return true
}

// proxyHostPattern is deliberately narrow: the value ends up in a Chromium
// command-line switch on Windows and in a Network.framework endpoint on
// macOS, so anything beyond a hostname / IPv4 / IPv6 literal is refused.
func isPlainProxyHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, r := range host {
		ok := r == '.' || r == '-' || r == ':' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return false
		}
	}
	return true
}

// normalizeProxyURL validates a user-entered proxy and returns its canonical
// "scheme://host:port" form. "host:port" alone means SOCKS5. An empty value
// is valid and means "no proxy". Errors are phrased for the settings panel.
func normalizeProxyURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		raw = "socks5://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("That proxy address is not valid. Example: socks5://127.0.0.1:1080")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "socks5" && scheme != "http" {
		return "", errors.New("Use a socks5:// or http:// proxy.")
	}
	if u.User != nil {
		return "", errors.New("Proxies that need a username and password are not supported yet.")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", errors.New("Enter only the proxy address and port, e.g. socks5://127.0.0.1:1080")
	}
	host := u.Hostname()
	if !isPlainProxyHost(host) {
		return "", errors.New("That proxy host name is not valid.")
	}
	port := u.Port()
	if port == "" {
		return "", errors.New("Include the port, e.g. socks5://127.0.0.1:1080")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", errors.New("The proxy port must be between 1 and 65535.")
	}
	return scheme + "://" + u.Host, nil
}

// proxyParts splits a normalized proxy into what the native engines need.
func proxyParts(normalized string) (scheme, host, port string, ok bool) {
	u, err := url.Parse(normalized)
	if err != nil || normalized == "" {
		return "", "", "", false
	}
	return u.Scheme, u.Hostname(), u.Port(), true
}

func getProxySetting() string {
	norm, err := normalizeProxyURL(loadSettings().Proxy)
	if err != nil {
		return ""
	}
	return norm
}

// setProxySetting saves a proxy (or clears it with ""), returning
// {proxy, restart} on success or {error} for the settings panel.
func setProxySetting(raw string) map[string]any {
	norm, err := normalizeProxyURL(raw)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	s := loadSettings()
	changed := s.Proxy != norm
	s.Proxy = norm
	if err := saveSettings(s); err != nil {
		return map[string]any{"error": "Could not save the proxy setting."}
	}
	if changed {
		if norm == "" {
			cacheDebugLog("proxy: cleared (takes effect on restart)")
		} else {
			cacheDebugLog("proxy: set to %s (takes effect on restart)", norm)
		}
	}
	return map[string]any{"proxy": norm, "restart": changed}
}

// proxyBrowserArgs are the Chromium switches for the saved proxy (WebView2).
func proxyBrowserArgs(saved string) []string {
	norm, err := normalizeProxyURL(saved)
	if err != nil || norm == "" {
		return nil
	}
	return []string{"--proxy-server=" + norm}
}
