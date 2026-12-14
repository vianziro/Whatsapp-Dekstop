package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func quickLookSupported(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".csv", ".txt", ".rtf", ".pdf":
		return true
	}
	return false
}

var previewSlots = make(chan struct{}, 2)

// Consume a completed transfer without exposing filesystem paths to the page.
func quickLookDownload(id string) bool {
	chunkedDownloads.Lock()
	d := chunkedDownloads.items[id]
	delete(chunkedDownloads.items, id)
	chunkedDownloads.Unlock()
	if d == nil {
		return false
	}
	defer os.Remove(d.path)
	if d.file.Close() != nil || d.size <= 0 || d.size > 128<<20 || !quickLookSupported(d.filename) {
		return false
	}
	select {
	case previewSlots <- struct{}{}:
	default:
		return false
	}
	dir, err := os.MkdirTemp("", "wa-preview-*")
	if err != nil {
		<-previewSlots
		return false
	}
	path := filepath.Join(dir, filepath.Base(d.filename))
	cmd := exec.Command("/usr/bin/qlmanage", "-p", path)
	if os.Rename(d.path, path) != nil || cmd.Start() != nil {
		os.RemoveAll(dir)
		<-previewSlots
		return false
	}
	go func() {
		defer func() { <-previewSlots }()
		defer os.RemoveAll(dir)
		debugLogProcessStats("preview-start")
		timer := time.AfterFunc(time.Hour, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
		if err := cmd.Wait(); err != nil {
			cacheDebugLog("Quick Look: %v", err)
		}
		debugLogProcessStats("preview-end")
	}()
	return true
}
