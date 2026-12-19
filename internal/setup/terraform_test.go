package setup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const providerStarter = "terraform-provider-emailauthn/examples/starter/main.tf"

func providerCheckouts() []string {
	checkouts := []string{filepath.Join("..", "..", "..")}
	out, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err == nil {
		checkouts = append(checkouts, filepath.Dir(filepath.Dir(strings.TrimSpace(string(out)))))
	}
	return checkouts
}

func TestStarterTerraformIsTheProvidersOwn(t *testing.T) {
	ours, err := os.ReadFile(filepath.Join("terraform", "main.tf"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range providerCheckouts() {
		path := filepath.Join(dir, providerStarter)
		theirs, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if !bytes.Equal(ours, theirs) {
			t.Fatalf("internal/setup/terraform/main.tf is not a copy of %s: copy it again", path)
		}
		return
	}
	t.Skip("terraform-provider-emailauthn is not checked out beside this repository")
}
