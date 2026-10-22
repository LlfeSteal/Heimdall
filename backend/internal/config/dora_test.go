package config

import (
	"reflect"
	"strings"
	"testing"
)

// SPEC E.1: DORA_ENVIRONMENT_TIERS — comma-separated DeploymentTier values, case ignored, default
// PRODUCTION; an unknown value fails at start-up.
func TestLoad_DoraTiers(t *testing.T) {
	t.Setenv("ROOT_GROUP", "org/delivery")
	t.Setenv("GITLAB_MOCK", "1")

	t.Setenv("DORA_ENVIRONMENT_TIERS", "")
	if cfg, err := Load(); err != nil || !reflect.DeepEqual(cfg.DoraTiers, []string{"PRODUCTION"}) {
		t.Errorf("unset → %v, %v; want [PRODUCTION]", cfg.DoraTiers, err)
	}
	for in, want := range map[string][]string{
		"production":                        {"PRODUCTION"},
		" Production , staging,,PRODUCTION": {"PRODUCTION", "STAGING"},
		"development,testing,other":         {"DEVELOPMENT", "TESTING", "OTHER"},
	} {
		t.Setenv("DORA_ENVIRONMENT_TIERS", in)
		if cfg, err := Load(); err != nil || !reflect.DeepEqual(cfg.DoraTiers, want) {
			t.Errorf("DORA_ENVIRONMENT_TIERS=%q → %v, %v; want %v", in, cfg.DoraTiers, err, want)
		}
	}
	for _, bad := range []string{"prod", "PRODUCTION,live"} {
		t.Setenv("DORA_ENVIRONMENT_TIERS", bad)
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "DORA_ENVIRONMENT_TIERS") {
			t.Errorf("DORA_ENVIRONMENT_TIERS=%q → err %v, want a start-up error naming the variable", bad, err)
		}
	}
	if !reflect.DeepEqual(DeploymentTiers, []string{"PRODUCTION", "STAGING", "TESTING", "DEVELOPMENT", "OTHER"}) {
		t.Errorf("DeploymentTiers = %v, want GitLab's DeploymentTier enum", DeploymentTiers)
	}
}
