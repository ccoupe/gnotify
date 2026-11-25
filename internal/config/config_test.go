package config

import (
	"os"
	"path/filepath"
	"testing"
)

func loadText(t *testing.T, text string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestDisplayFontDefaults(t *testing.T) {
	cfg, err := loadText(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Display.FontName != "" || cfg.Display.FontHeight != 96 {
		t.Fatalf("unexpected font defaults: %+v", cfg.Display)
	}
}

func TestDisplayFontSettings(t *testing.T) {
	cfg, err := loadText(t, "[display]\nfont_name = ' DejaVu Sans '\nfont_height = 102.5\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Display.FontName != "DejaVu Sans" || cfg.Display.FontHeight != 102.5 {
		t.Fatalf("font settings not preserved: %+v", cfg.Display)
	}
}

func TestDisplayFontRejectsInvalidHeight(t *testing.T) {
	for _, value := range []string{"-1", "nan", "inf", "-inf", "1e100"} {
		t.Run(value, func(t *testing.T) {
			if _, err := loadText(t, "[display]\nfont_height = "+value+"\n"); err == nil {
				t.Fatal("invalid font height accepted")
			}
		})
	}
}

func TestIdleDefaults(t *testing.T) {
	cfg, err := loadText(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Idle.Enabled == nil || !*cfg.Idle.Enabled {
		t.Fatalf("idle should be enabled by default: %+v", cfg.Idle)
	}
	if cfg.Idle.DelaySec != 120 {
		t.Fatalf("delay default = %d, want 120", cfg.Idle.DelaySec)
	}
	if cfg.Idle.DateFormat != "02/01" {
		t.Fatalf("date format default = %q, want 02/01", cfg.Idle.DateFormat)
	}
	if cfg.Idle.TimeFormat != "15:04" {
		t.Fatalf("time format default = %q, want 15:04", cfg.Idle.TimeFormat)
	}
}

func TestIdleDisabled(t *testing.T) {
	cfg, err := loadText(t, "[idle]\nenabled = false\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Idle.Enabled == nil || *cfg.Idle.Enabled {
		t.Fatalf("explicit enabled=false must disable the idle screensaver: %+v", cfg.Idle)
	}
}

func TestIdleOverrides(t *testing.T) {
	cfg, err := loadText(t, "[idle]\ndelay_seconds = 45\ndate_format = '2006/01/02'\ntime_format = '03:04 PM'\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Idle.DelaySec != 45 || cfg.Idle.DateFormat != "2006/01/02" || cfg.Idle.TimeFormat != "03:04 PM" {
		t.Fatalf("idle overrides not applied: %+v", cfg.Idle)
	}
}
