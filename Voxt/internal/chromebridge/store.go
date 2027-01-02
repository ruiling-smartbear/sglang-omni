package chromebridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// StoreID is pinned in both binaries after the first Web Store draft upload.
// Empty builds leave the developer's host and extension alone.
const StoreID = ""

type registration struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Origins     []string `json:"allowed_origins"`
}

func RegisterStoreHost() error {
	if runtime.GOOS != "darwin" || StoreID == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return registerHost(home, filepath.Join(filepath.Dir(exe), "..", "Resources", "helper", "voxt-chrome-host"), StoreID)
}

// The manifest points into the signed bundle. Replacing the app in place
// updates the executable without a second installer or a copied binary.
func registerHost(home, host, id string) error {
	if !extension.MatchString(id) || !filepath.IsAbs(host) {
		return errors.New("invalid Chrome host configuration")
	}
	info, err := os.Lstat(host)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return errors.New("invalid Chrome host executable")
	}
	dir := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "NativeMessagingHosts")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return errors.New("unsafe Chrome registration path")
	}
	info, err = os.Stat(dir)
	if err != nil || info.Mode().Perm()&0022 != 0 {
		return errors.New("unsafe Chrome registration directory")
	}
	const name = "dev.voxt.chrome_bridge"
	path := filepath.Join(dir, name+".json")
	origin := "chrome-extension://" + id + "/"
	reg := registration{name, "Voxt task browser", host, "stdio", []string{origin}}
	data, err := json.Marshal(reg)
	if err != nil {
		return err
	}
	if st, e := os.Lstat(path); e == nil {
		if !st.Mode().IsRegular() {
			return errors.New("unexpected Chrome registration file")
		}
		old, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		var previous registration
		if json.Unmarshal(old, &previous) != nil || previous.Name != name || len(previous.Origins) != 1 || previous.Origins[0] != origin {
			return errors.New("another Chrome extension is registered")
		}
		if previous.Path == host && previous.Type == "stdio" {
			return nil
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	f, err := os.CreateTemp(dir, ".voxt-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
