package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

var historyMu sync.Mutex

type downloadRecord struct {
	ID   string
	Path string
}

func historyPath() string {
	id := os.Getenv("WA_DESK_PROFILE_UUID")
	if id == "" {
		id = "default"
	}
	if !isSafeAccountPathElement(id) {
		return ""
	}
	return filepath.Join(filepath.Dir(accountRegistryFilePath()), "downloads-"+id+".json")
}

func readDownloads(path string) []downloadRecord {
	var items []downloadRecord
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &items) != nil {
		return nil
	}
	return items
}

func finishMacDownload(id string) string {
	path := historyPath()
	saved := finishChunkedDownload(id)
	if saved == "" || path == "" {
		return saved
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	items := []downloadRecord{{newAccountID(), saved}}
	for _, entry := range readDownloads(path) {
		if entry.Path != saved {
			items = append(items, entry)
		}
		if len(items) == 50 {
			break
		}
	}
	data, err := json.Marshal(items)
	if err == nil {
		file, createErr := os.CreateTemp(filepath.Dir(path), "downloads-*.tmp")
		if createErr != nil {
			return saved
		}
		defer os.Remove(file.Name())
		_, err = file.Write(data)
		closeErr := file.Close()
		if err == nil && closeErr == nil {
			err = os.Rename(file.Name(), path)
		}
		if closeErr != nil {
			err = closeErr
		}
	}
	if err != nil {
		cacheDebugLog("download history write failed")
	}
	return saved
}

// Only an opaque ID and display name cross the bridge.
func listDownloads() []map[string]string {
	rows := make([]map[string]string, 0)
	for _, entry := range readDownloads(historyPath()) {
		rows = append(rows, map[string]string{"id": entry.ID, "name": filepath.Base(entry.Path)})
	}
	return rows
}

func openRecentDownload(id string) bool {
	for _, entry := range readDownloads(historyPath()) {
		if entry.ID == id {
			return openFileInDefaultApp(entry.Path)
		}
	}
	return false
}

func clearDownloads() bool {
	historyMu.Lock()
	defer historyMu.Unlock()
	err := os.Remove(historyPath())
	return err == nil || os.IsNotExist(err)
}
