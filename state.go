package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type installState struct {
	Completed map[string]bool `json:"completed"`
	LastError string          `json:"last_error,omitempty"`
	UpdatedAt string          `json:"updated_at"`
}

func stateFilePath(root string) string {
	return filepath.Join(root, ".readwire", "install_state.json")
}

func loadInstallState(root string) *installState {
	raw, err := os.ReadFile(stateFilePath(root))
	if err != nil {
		return &installState{Completed: map[string]bool{}}
	}
	var st installState
	if err := json.Unmarshal(raw, &st); err != nil || st.Completed == nil {
		return &installState{Completed: map[string]bool{}}
	}
	return &st
}

func saveInstallState(root string, st *installState) {
	if st == nil {
		return
	}
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	p := stateFilePath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if data, err := json.MarshalIndent(st, "", "  "); err == nil {
		_ = os.WriteFile(p, data, 0o644)
	}
}

func clearInstallState(root string) {
	_ = os.Remove(stateFilePath(root))
}
