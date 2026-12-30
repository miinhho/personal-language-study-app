package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Task Scheduler starts the program directly, outside the installer's environment.
type installation struct {
	Project, Owner, Database      string
	Generate, FCM                 bool
	Node, Adapter, Codex, Lexicon string
	Emulator                      string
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
		if !regularFile(c.Codex) {
			c.Codex = installedCodex()
		}
		if !regularFile(c.Codex) || !regularFile(c.Node) || !regularFile(c.Adapter) || !regularFile(c.Lexicon) {
			mode += "; check Codex, Node, adapter and lexicon"
			return args, nil
		}
		if err := os.Setenv("CODEX_PATH", c.Codex); err != nil {
			return nil, err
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

// The Store version directory changes on update. The scheduler does not
// inherit the PATH of the shell that installed the study program.
func installedCodex() string {
	if path, err := exec.LookPath("codex.exe"); err == nil {
		return path
	}
	const packages = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	key, err := registry.OpenKey(registry.CURRENT_USER, packages, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return ""
	}
	defer key.Close()
	names, _ := key.ReadSubKeyNames(-1)
	for _, name := range names {
		if !strings.HasPrefix(name, "OpenAI.Codex_") || !strings.HasSuffix(name, "__2p2nqsd0c76g0") {
			continue
		}
		pkg, err := registry.OpenKey(key, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		dir, _, err := pkg.GetStringValue("PackageRootFolder")
		pkg.Close()
		if err != nil || !filepath.IsAbs(dir) || filepath.Base(dir) != name {
			continue
		}
		if path := filepath.Join(dir, "app", "resources", "codex.exe"); regularFile(path) {
			return path
		}
	}
	return ""
}
