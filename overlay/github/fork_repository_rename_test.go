package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
