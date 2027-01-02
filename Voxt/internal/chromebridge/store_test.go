package chromebridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreRegistration(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	for _, location := range []string{"Voxt", "Voxt", "Moved app"} {
		host := filepath.Join(home, location)
		if err := os.WriteFile(host, []byte("test"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := registerHost(home, host, id); err != nil {
			t.Fatal(err)
		}
		if registerHost(home, host, strings.Repeat("b", 32)) == nil {
			t.Fatal("replaced another origin")
		}
		var r registration
		raw, err := os.ReadFile(filepath.Join(home, "Library/Application Support/Google/Chrome/NativeMessagingHosts/dev.voxt.chrome_bridge.json"))
		if err != nil || json.Unmarshal(raw, &r) != nil || r.Path != host || len(r.Origins) != 1 || r.Origins[0] != "chrome-extension://"+id+"/" {
			t.Fatal(string(raw), err)
		}
	}
}
