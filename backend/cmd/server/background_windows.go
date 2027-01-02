package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Task Scheduler starts the program directly, outside the installer's environment.
type installation struct {
	Project, Owner, Database string
	Generate, FCM            bool
	Node, Adapter, Lexicon   string
	Emulator                 string
}

func backgroundArgs() ([]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(exe)
	mode := "startup failed; check settings, credentials and database"
	defer func() {
		_ = os.WriteFile(filepath.Join(root, "launcher.txt"), []byte(time.Now().Format(time.RFC3339)+" "+mode+"\n"), 0600)
	}()
	var c installation
	if err := readSettings(filepath.Join(root, "settings.json"), &c); err != nil {
		return nil, err
	}
	if err := c.environment(root); err != nil {
		return nil, err
	}
	args := []string{"-run", "-db", c.Database, "-project", c.Project, "-owner", c.Owner}
	mode = "launching sync only"
	if c.Generate {
		if !regularFile(c.Node) || !regularFile(c.Adapter) || !regularFile(c.Lexicon) {
			mode += "; check Node, adapter and lexicon"
			return args, nil
		}
		args = append(args, "-lexicon", c.Lexicon, "--", c.Node, c.Adapter)
		mode = "launching sync and generation"
	}
	return args, nil
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readSettings(path string, dest any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dest)
}

func (c installation) environment(root string) error {
	if err := os.Unsetenv("STUDY_FCM"); err != nil {
		return err
	}
	if strings.HasPrefix(c.Project, "demo-") {
		if c.Emulator == "" {
			return errors.New("missing demo emulator")
		}
		return os.Setenv("FIRESTORE_EMULATOR_HOST", c.Emulator)
	}
	if c.Emulator != "" || os.Getenv("FIRESTORE_EMULATOR_HOST") != "" {
		return errors.New("production cannot use emulator")
	}
	path := filepath.Join(root, "gcloud", "application_default_credentials.json")
	var adc struct {
		Type   string
		Target string `json:"service_account_impersonation_url"`
	}
	if err := readSettings(path, &adc); err != nil {
		return err
	}
	target, err := url.PathUnescape(adc.Target)
	if err != nil || adc.Type != "impersonated_service_account" || target != "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/study-pc-sync@"+c.Project+".iam.gserviceaccount.com:generateAccessToken" {
		return errors.New("wrong ADC target")
	}
	if err := os.Setenv("GOOGLE_APPLICATION_CREDENTIALS", path); err != nil {
		return err
	}
	if c.FCM {
		return os.Setenv("STUDY_FCM", "1")
	}
	return nil
}
