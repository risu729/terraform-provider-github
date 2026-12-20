package github

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestForkRepositoryRefresh(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		archived bool
		omit     bool
	}{
		{"archived", true, false},
		{"active", false, false},
		{"archived omissions", true, true},
		{"active omissions", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			before := map[string]any{
				"allow_auto_merge":            false,
				"allow_merge_commit":          true,
				"allow_rebase_merge":          true,
				"allow_squash_merge":          true,
				"allow_update_branch":         false,
				"allow_forking":               false,
				"delete_branch_on_merge":      false,
				"web_commit_signoff_required": false,
				"has_downloads":               true,
				"merge_commit_message":        "BLANK",
				"merge_commit_title":          "PR_TITLE",
				"squash_merge_commit_message": "BLANK",
				"squash_merge_commit_title":   "COMMIT_OR_PR_TITLE",
			}
			settings := map[string]any{
				"allow_auto_merge":            true,
				"allow_merge_commit":          false,
				"allow_rebase_merge":          false,
				"allow_squash_merge":          false,
				"allow_update_branch":         true,
				"allow_forking":               true,
				"delete_branch_on_merge":      true,
				"web_commit_signoff_required": true,
				"has_downloads":               false,
				"merge_commit_message":        "PR_TITLE",
				"merge_commit_title":          "MERGE_MESSAGE",
				"squash_merge_commit_message": "COMMIT_MESSAGES",
				"squash_merge_commit_title":   "PR_TITLE",
			}
			mux := http.NewServeMux()
			mux.HandleFunc("GET /repos/lab/example", func(w http.ResponseWriter, _ *http.Request) {
				body := map[string]any{"id": 123, "archived": tc.archived}
				if !tc.omit {
					maps.Copy(body, settings)
				}
				if err := json.NewEncoder(w).Encode(body); err != nil {
					t.Error(err)
				}
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			resource := resourceGithubRepository()
			d := schema.TestResourceDataRaw(t, resource.Schema, before)
			d.SetId("example")
			if diags := resource.ReadContext(t.Context(), d, meta); diags.HasError() {
				t.Fatal(diags)
			}
			for key, want := range settings {
				if tc.omit {
					want = resource.Schema[key].Type.Zero()
					if tc.archived {
						want = before[key]
					}
				}
				if got := d.Get(key); got != want {
					t.Errorf("%s: got %v, want %v", key, got, want)
				}
			}
		})
	}
}
