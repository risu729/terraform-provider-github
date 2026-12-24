package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// A rename keeps the repository ID. Replacing these resources would turn the settings off and on again.
func TestForkRepositoryRename(t *testing.T) {
	t.Parallel()

	resources := map[string]struct {
		resource *schema.Resource
		id       string
	}{
		"vulnerability alerts": {resourceGithubRepositoryVulnerabilityAlerts(), "123"},
		"security updates":     {resourceGithubRepositoryDependabotSecurityUpdates(), "before"},
	}
	for _, tc := range []struct {
		name     string
		beforeID int
		afterID  int
		replace  bool
	}{
		{"renamed by the same plan", 123, 0, false},
		{"renamed already", 123, 123, false},
		{"another repository", 123, 456, true},
		{"old repository gone", 0, 456, true},
	} {
		for kind, target := range resources {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				ids := map[string]int{"before": tc.beforeID, "after": tc.afterID}
				mux := http.NewServeMux()
				mux.HandleFunc("GET /repos/lab/{name}", func(w http.ResponseWriter, r *http.Request) {
					id := ids[r.PathValue("name")]
					if id == 0 {
						http.NotFound(w, r)
						return
					}
					if err := json.NewEncoder(w).Encode(map[string]any{"id": id}); err != nil {
						t.Error(err)
					}
				})
				server := httptest.NewServer(mux)
				defer server.Close()
				meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}

				state := &terraform.InstanceState{ID: target.id, Attributes: map[string]string{
					"id": target.id, "repository": "before", "repository_id": "123", "enabled": "true",
				}}
				config := terraform.NewResourceConfigRaw(map[string]any{"repository": "after", "enabled": true})
				diff, err := target.resource.Diff(t.Context(), state, config, meta)
				if err != nil {
					t.Fatal(err)
				}
				if diff == nil || diff.Attributes["repository"] == nil || diff.Attributes["repository"].New != "after" {
					t.Fatalf("expected the new name in the diff, got %v", diff)
				}
				if diff.RequiresNew() != tc.replace {
					t.Fatalf("replace = %t, want %t", diff.RequiresNew(), tc.replace)
				}
			})
		}
	}
}

// Saving the new name after a failed update would make every later refresh look up the wrong repository.
func TestForkRepositoryRenameFailure(t *testing.T) {
	t.Parallel()

	for kind, target := range map[string]struct {
		resource *schema.Resource
		id       string
	}{
		"vulnerability alerts": {resourceGithubRepositoryVulnerabilityAlerts(), "123"},
		"security updates":     {resourceGithubRepositoryDependabotSecurityUpdates(), "before"},
	} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.NotFoundHandler())
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			state := &terraform.InstanceState{ID: target.id, Attributes: map[string]string{
				"id": target.id, "repository": "before", "repository_id": "123", "enabled": "true",
			}}
			config := terraform.NewResourceConfigRaw(map[string]any{"repository": "typo", "enabled": true})
			diff, err := target.resource.Diff(t.Context(), state, config, meta)
			if err != nil {
				t.Fatal(err)
			}
			got, diags := target.resource.Apply(t.Context(), state, diff, meta)
			if !diags.HasError() {
				t.Fatal("expected the update to fail")
			}
			if got.ID != target.id || got.Attributes["repository"] != "before" {
				t.Fatalf("state = %s %q, want the old repository", got.ID, got.Attributes["repository"])
			}
		})
	}
}

func TestForkRepositoryRenameApply(t *testing.T) {
	t.Parallel()

	for kind, target := range map[string]struct {
		resource *schema.Resource
		oldID    string
		newID    string
		path     string
	}{
		"vulnerability alerts": {resourceGithubRepositoryVulnerabilityAlerts(), "123", "123", "vulnerability-alerts"},
		"security updates":     {resourceGithubRepositoryDependabotSecurityUpdates(), "before", "after", "automated-security-fixes"},
	} {
		for _, enabled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/%t", kind, enabled), func(t *testing.T) {
				t.Parallel()

				var renamed atomic.Bool
				mux := http.NewServeMux()
				// The plan looks up the new name before the repository has it.
				mux.HandleFunc("GET /repos/lab/after", func(w http.ResponseWriter, r *http.Request) {
					if !renamed.Load() {
						http.NotFound(w, r)
						return
					}
					if err := json.NewEncoder(w).Encode(map[string]any{"id": 123}); err != nil {
						t.Error(err)
					}
				})
				mux.HandleFunc("GET /repos/lab/after/automated-security-fixes", func(w http.ResponseWriter, _ *http.Request) {
					if err := json.NewEncoder(w).Encode(map[string]any{"enabled": enabled, "paused": false}); err != nil {
						t.Error(err)
					}
				})
				mux.HandleFunc("PUT /repos/lab/after/"+target.path, func(w http.ResponseWriter, _ *http.Request) {
					if !enabled {
						t.Error("the update turned the setting on")
					}
					w.WriteHeader(http.StatusNoContent)
				})
				mux.HandleFunc("DELETE /repos/lab/after/vulnerability-alerts", func(w http.ResponseWriter, _ *http.Request) {
					if enabled {
						t.Error("the update turned alerts off")
					}
					w.WriteHeader(http.StatusNoContent)
				})
				// GitHub answers 422 while vulnerability alerts are off.
				mux.HandleFunc("DELETE /repos/lab/after/automated-security-fixes", func(w http.ResponseWriter, _ *http.Request) {
					t.Error("unexpected request to turn security updates off")
					w.WriteHeader(http.StatusUnprocessableEntity)
				})
				server := httptest.NewServer(mux)
				defer server.Close()
				meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}

				state := &terraform.InstanceState{ID: target.oldID, Attributes: map[string]string{
					"id": target.oldID, "repository": "before", "repository_id": "123", "enabled": strconv.FormatBool(enabled),
				}}
				config := terraform.NewResourceConfigRaw(map[string]any{"repository": "after", "enabled": enabled})
				diff, err := target.resource.Diff(t.Context(), state, config, meta)
				if err != nil {
					t.Fatal(err)
				}
				if diff.RequiresNew() {
					t.Fatal("the rename replaces the resource")
				}
				renamed.Store(true)
				got, diags := target.resource.Apply(t.Context(), state, diff, meta)
				if diags.HasError() {
					t.Fatal(diags)
				}
				want := strconv.FormatBool(enabled)
				if got.ID != target.newID || got.Attributes["repository"] != "after" || got.Attributes["enabled"] != want {
					t.Fatalf("state = %s %v", got.ID, got.Attributes)
				}
			})
		}
	}
}
