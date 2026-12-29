package extension

import (
	"encoding/json"
	"testing"
)

func TestForStore(t *testing.T) {
	for _, firefox := range []bool{false, true} {
		files, err := ForStore(firefox)
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			Key      string
			Settings struct {
				Gecko struct {
					ID   string
					Data struct{ Required []string } `json:"data_collection_permissions"`
				}
			} `json:"browser_specific_settings"`
		}
		if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
			t.Fatal(err)
		}
		if manifest.Key != "" {
			t.Error("a store refuses a key")
		}
		gecko := manifest.Settings.Gecko
		if firefox && (gecko.ID != FirefoxID || len(gecko.Data.Required) != len(firefoxData)) {
			t.Errorf("Firefox gets %+v", gecko)
		}
		if !firefox && gecko.ID != "" {
			t.Error("only Firefox knows these settings")
		}
	}
}
