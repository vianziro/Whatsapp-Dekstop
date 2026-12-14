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
