package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadHistoryIsolation(t *testing.T) {
	withAccountRegistryFile(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WA_DESK_PROFILE_UUID", "")
	if err := saveSettings(&AppSettings{DownloadDir: filepath.Join(home, "Downloads")}); err != nil {
		t.Fatal(err)
	}
	if !beginChunkedDownload("history", "sample.txt") || !appendDownloadChunk("history", "YWJj") {
		t.Fatal("staging")
	}
	saved := finishMacDownload("history")
	rows := listDownloads()
	if saved == "" || len(rows) != 1 || rows[0]["name"] != "sample.txt" {
		t.Fatal("history missing")
	}
	t.Setenv("WA_DESK_PROFILE_UUID", newAccountID())
	if len(listDownloads()) != 0 || openRecentDownload(rows[0]["id"]) {
		t.Fatal("history crossed accounts")
	}
	t.Setenv("WA_DESK_PROFILE_UUID", "")
	if len(listDownloads()) != 1 || !clearDownloads() || len(listDownloads()) != 0 {
		t.Fatal("clear history")
	}
	if _, err := os.Stat(saved); err != nil {
		t.Fatal(err)
	}
}

func TestMacPanelIsolation(t *testing.T) {
	withAccountRegistryFile(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WA_DESK_PROFILE_UUID", "")
	if panelAction(panelRequest{Action: "preview", Enabled: false}) != true || !loadSettings().HideNotificationText {
		t.Fatal("notification preview setting lost")
	}
	if panelAction(panelRequest{Action: "mode", Value: "bad"}) != false {
		t.Fatal("invalid mode")
	}
	if panelAction(panelRequest{Action: "look", Value: "/tmp/test.pdf"}) != false {
		t.Fatal("arbitrary path accepted")
	}
	t.Setenv("WA_DESK_PROFILE_UUID", newAccountID())
	for _, action := range []string{"clear", "look", "sound", "monthly", "folder", "mode"} {
		if panelAction(panelRequest{Action: action}) != false {
			t.Fatal("stale profile", action)
		}
	}
}

func TestLightVisualsPowerPolicy(t *testing.T) {
	for _, mode := range []string{"", "auto", "normal", "light"} {
		if lightVisuals(mode, true) != (mode != "normal") || lightVisuals(mode, false) != (mode == "light") {
			t.Fatal(mode)
		}
	}
}
