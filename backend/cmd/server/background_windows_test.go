package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTaskCredentialsAndDelivery(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "gcloud"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "gcloud", "application_default_credentials.json")
	const data = `{"type":"impersonated_service_account","service_account_impersonation_url":"https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/study-pc-sync%40test-study.iam.gserviceaccount.com:generateAccessToken"}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "unrelated")
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	t.Setenv("STUDY_FCM", "")
	c := installation{Project: "test-study", FCM: true}
	if err := c.environment(root); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") != path || os.Getenv("STUDY_FCM") != "1" {
		t.Fatal("private credentials or FCM missing")
	}
	c.Project = "another-study"
	if c.environment(root) == nil {
		t.Fatal("accepted credentials for the wrong account")
	}
	c.Project = "demo-test"
	c.Emulator = "127.0.0.1:8080"
	if err := c.environment(root); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("STUDY_FCM") != "" || os.Getenv("FIRESTORE_EMULATOR_HOST") != c.Emulator {
		t.Fatal("invalid emulator environment")
	}
}
