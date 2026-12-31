package config

import (
	"strings"
	"testing"

	"github.com/SR-G/argweave"
)

func TestFolderTemplateOption(t *testing.T) {
	var cfg Config
	parser, err := argweave.New(&cfg, argweave.AppConfig{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse([]string{"--cookie", "test"}); err != nil {
		t.Fatal(err)
	}
	if cfg.FolderTemplate != "Heroes Infinite - {{if .YEAR_ISO}}{{.YEAR_ISO}} - {{end}}{{.TITLE}}" {
		t.Fatalf("default folder template = %q", cfg.FolderTemplate)
	}
	cfg = Config{}
	parser, err = argweave.New(&cfg, argweave.AppConfig{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse([]string{"--cookie", "test", "--folder-template", "{{.DATE}} - {{.TITLE}}"}); err != nil {
		t.Fatal(err)
	}
	if cfg.FolderTemplate != "{{.DATE}} - {{.TITLE}}" {
		t.Fatalf("folder template = %q", cfg.FolderTemplate)
	}
	cfg.FolderTemplate = "{{"
	for _, err := range cfg.Validate() {
		if strings.Contains(err.Error(), "invalid --folder-template") {
			return
		}
	}
	t.Fatal("expected invalid template error")
}

func TestListRejectsItemFilter(t *testing.T) {
	cfg := Config{List: true, Items: []string{"Lazarus"}}
	errs := cfg.Validate()
	for _, err := range errs {
		if strings.Contains(err.Error(), "--item cannot be used with --list") {
			return
		}
	}
	t.Fatalf("expected --list and --item to conflict, got %v", errs)
}
