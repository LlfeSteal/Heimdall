// Package config reads the process environment (SPEC Amendment A.2 + implementation notes).
package config

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	GitLabURL   string // e.g. https://gitlab.example.com
	GitLabToken string
	RootGroup   string // required
	GroupTerm   string // default "Team"
	Port        string // default "8080"
	Mock        bool   // GITLAB_MOCK=1 → serve fixture data instead of a real GitLab
	StaticDir   string // optional: serve the built SPA from here

	MaxConcurrency int           // GITLAB_MAX_CONCURRENCY: GitLab requests in flight; 0 → gitlab default (12)
	ReadTimeout    time.Duration // GITLAB_READ_TIMEOUT: deadline of one GitLab read; 0 → service default (90s)

	// BlockedStatuses (BLOCKED_STATUSES, comma-separated): the GitLab statuses of a blocked
	// issue (Amendment D); nil when unset → the service default ("Blocked").
	BlockedStatuses []string

	// DoraTiers (DORA_ENVIRONMENT_TIERS, comma-separated, case ignored): the deployment tiers the
	// DORA metrics count (Amendment E.1), upper-cased and de-duplicated; ["PRODUCTION"] when unset.
	DoraTiers []string

	// FlowFeatureLabels (FLOW_FEATURE_LABELS) and FlowDefectLabels (FLOW_DEFECT_LABELS),
	// comma-separated: the labels of a feature and of a defect in the flow (Amendment G.1); nil
	// when unset → the service defaults (type::feature; type::bug, type::incident).
	FlowFeatureLabels []string
	FlowDefectLabels  []string
}

// DeploymentTiers are GitLab's DeploymentTier values, the accepted DORA_ENVIRONMENT_TIERS.
var DeploymentTiers = []string{"PRODUCTION", "STAGING", "TESTING", "DEVELOPMENT", "OTHER"}

func Load() (Config, error) {
	c := Config{
		GitLabURL:   strings.TrimRight(os.Getenv("GITLAB_URL"), "/"),
		GitLabToken: os.Getenv("GITLAB_TOKEN"),
		RootGroup:   strings.Trim(os.Getenv("ROOT_GROUP"), "/"),
		GroupTerm:   getenv("GROUP_TERM", "Team"),
		Port:        getenv("PORT", "8080"),
		Mock:        os.Getenv("GITLAB_MOCK") == "1",
		StaticDir:   os.Getenv("STATIC_DIR"),

		BlockedStatuses: list(os.Getenv("BLOCKED_STATUSES")),

		FlowFeatureLabels: list(os.Getenv("FLOW_FEATURE_LABELS")),
		FlowDefectLabels:  list(os.Getenv("FLOW_DEFECT_LABELS")),
	}
	var err error
	if c.MaxConcurrency, err = positiveInt("GITLAB_MAX_CONCURRENCY"); err != nil {
		return c, err
	}
	if c.ReadTimeout, err = duration("GITLAB_READ_TIMEOUT"); err != nil {
		return c, err
	}
	if c.DoraTiers, err = doraTiers("DORA_ENVIRONMENT_TIERS"); err != nil {
		return c, err
	}
	if c.RootGroup == "" {
		return c, errors.New("ROOT_GROUP is required")
	}
	if !c.Mock && c.GitLabURL == "" {
		return c, errors.New("GITLAB_URL is required (or set GITLAB_MOCK=1)")
	}
	return c, nil
}

// list splits a comma-separated value: spaces trimmed, empty entries and duplicates (case
// ignored) dropped; nil when nothing is left.
func list(v string) []string {
	var out []string
	seen := map[string]bool{}
	for _, item := range strings.Split(v, ",") {
		item = strings.TrimSpace(item)
		if key := strings.ToLower(item); item != "" && !seen[key] {
			seen[key] = true
			out = append(out, item)
		}
	}
	return out
}

// doraTiers reads a list of DeploymentTiers values, case ignored; an unknown one is an error.
func doraTiers(k string) ([]string, error) {
	tiers := list(strings.ToUpper(os.Getenv(k)))
	if len(tiers) == 0 {
		return []string{"PRODUCTION"}, nil
	}
	for _, tier := range tiers {
		if !slices.Contains(DeploymentTiers, tier) {
			return nil, fmt.Errorf("%s: unknown deployment tier %q (expected %s)", k, tier, strings.Join(DeploymentTiers, ", "))
		}
	}
	return tiers, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func positiveInt(k string) (int, error) {
	v := os.Getenv(k)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", k, v)
	}
	return n, nil
}

// duration accepts a Go duration ("90s", "2m") or a number of seconds ("90").
func duration(k string) (time.Duration, error) {
	v := os.Getenv(k)
	if v == "" {
		return 0, nil
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second, nil
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d, nil
	}
	return 0, fmt.Errorf("%s must be a positive duration such as 90s, got %q", k, v)
}
