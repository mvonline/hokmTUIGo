package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type localProfile struct {
	Nickname string `json:"nickname"`
}

func defaultProfilePath() string {
	if path := os.Getenv("HOKM_PROFILE_PATH"); path != "" {
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "hokm-profile.json"
	}
	return filepath.Join(dir, "hokm-cli", "profile.json")
}

// LoadLocalNickname returns the nickname saved by the local terminal client.
func LoadLocalNickname() (string, error) {
	data, err := os.ReadFile(defaultProfilePath())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	var profile localProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return "", err
	}
	return strings.TrimSpace(profile.Nickname), nil
}

func saveLocalNickname(path, nickname string) error {
	data, err := json.Marshal(localProfile{Nickname: nickname})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
