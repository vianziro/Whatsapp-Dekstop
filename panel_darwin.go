package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"os"
	"os/exec"
)

type panelRequest struct {
	Action, Profile, Value string
	Enabled                bool
}

func lightVisuals(mode string, battery bool) bool {
	return mode == "light" || (mode != "normal" && battery)
}

func panelAction(req panelRequest) any {
	profile := os.Getenv("WA_DESK_PROFILE_UUID")
	if req.Action == "load" {
		s := loadSettings()
		return map[string]any{"profile": profile, "visual": s.VisualMode, "mode": memoryMode(s), "sound": !s.MuteNotificationSound, "preview": !s.HideNotificationText, "monthly": s.OrganizeByMonth, "folder": s.DownloadDir, "files": listDownloads()}
	}
	if req.Profile != profile {
		return false
	}
	switch req.Action {
	case "clear":
		return clearDownloads()
	case "reveal", "look":
		for _, item := range readDownloads(historyPath()) {
			if item.ID != req.Value {
				continue
			}
			info, err := os.Lstat(item.Path)
			if err != nil || !info.Mode().IsRegular() {
				return false
			}
			if req.Action == "look" {
				if !quickLookSupported(item.Path) {
					return false
				}
				select {
				case previewSlots <- struct{}{}:
				default:
					return false
				}
				cmd := exec.Command("/usr/bin/qlmanage", "-p", item.Path)
				if cmd.Start() != nil {
					<-previewSlots
					return false
				}
				go func() { defer func() { <-previewSlots }(); _ = cmd.Wait() }()
				return true
			}
			return exec.Command("/usr/bin/open", "-R", item.Path).Run() == nil
		}
		return false
	case "mode":
		return setMemoryModeAndApply(req.Value)
	}
	s := loadSettings()
	switch req.Action {
	case "visual":
		if req.Value != "light" && req.Value != "normal" && req.Value != "auto" {
			return false
		}
		s.VisualMode = req.Value
		if saveSettings(s) != nil {
			return false
		}
		refreshVisualMode()
		return true
	case "sound":
		s.MuteNotificationSound = !req.Enabled
	case "preview":
		s.HideNotificationText = !req.Enabled
	case "monthly":
		s.OrganizeByMonth = req.Enabled
	case "folder":
		if validateDownloadDir(req.Value) != nil {
			return false
		}
		s.DownloadDir = req.Value
	default:
		return false
	}
	return saveSettings(s) == nil
}

func setMemoryModeAndApply(mode string) bool {
	if mode != "balanced" && mode != "performance" && mode != "saver" {
		return false
	}
	saved := setMemoryMode(mode)
	applyMemoryMode(saved)
	return saved == mode
}

//export deskPanelAction
func deskPanelAction(raw *C.char) *C.char {
	var req panelRequest
	if json.Unmarshal([]byte(C.GoString(raw)), &req) != nil {
		return C.CString("false")
	}
	result, _ := json.Marshal(panelAction(req))
	return C.CString(string(result))
}
