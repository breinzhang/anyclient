package profile

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListAWSProfiles(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	credentialsPath := filepath.Join(dir, "credentials")
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credentialsPath)
	service := NewService(NewStoreAt(filepath.Join(dir, "anyclient.json")))

	names, err := service.ListAWSProfiles()
	if err != nil || len(names) != 0 {
		t.Fatalf("ListAWSProfiles with missing files = %v, %v", names, err)
	}
	const sharedConfig = "[default]\n[profile\tdev] # work\n[sso-session work]\n[services local]\n[ignored]\n"
	if err := os.WriteFile(configPath, []byte(sharedConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsPath, []byte("[dev]\n[legacy] ; comment\n[profile ignored]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	names, err = service.ListAWSProfiles()
	if want := []string{"default", "dev", "legacy"}; err != nil || !slices.Equal(names, want) {
		t.Fatalf("ListAWSProfiles = %v, %v, want %v", names, err, want)
	}
}
