package catalog_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// A monitor is a separate design. Mini alone has no second source for comparison.
func TestMonitoringLabNeedsBothSources(t *testing.T) {
	root := filepath.Join("..", "..")
	project := filepath.Join(root, "courses", "wazuh-practical")
	config, err := os.ReadFile(filepath.Join(root, "blueprints", "goad-wazuh", "range-config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.FolderPackage(project, nil); err == nil {
		t.Fatal("built the practical without the monitoring design")
	}
	if _, err := catalog.FolderPackage(project, map[string][]byte{"quay-mini": config}); err == nil {
		t.Fatal("accepted a monitoring Range under the wrong design ID")
	}
}
