package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestForkVulnerabilityAlerts(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		archived bool
		status   int
		repoID   int
		wantErr  bool
	}{
		{"archived disabled", true, http.StatusNotFound, 123, false},
		{"archived enabled", true, http.StatusNoContent, 123, false},
		{"active disabled", false, http.StatusNotFound, 123, false},
		{"access denied", true, http.StatusForbidden, 123, true},
		{"repository gone", true, http.StatusNotFound, 0, true},
		{"name reused", true, http.StatusNotFound, 456, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mux := http.NewServeMux()
			mux.HandleFunc("GET /repos/lab/example", func(w http.ResponseWriter, r *http.Request) {
				if tc.repoID == 0 {
					http.NotFound(w, r)
					return
				}
				if err := json.NewEncoder(w).Encode(map[string]any{"id": tc.repoID, "archived": tc.archived}); err != nil {
					t.Error(err)
				}
			})
			mux.HandleFunc("GET /repos/lab/example/vulnerability-alerts", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			resource := resourceGithubRepositoryVulnerabilityAlerts()
			d := schema.TestResourceDataRaw(t, resource.Schema, nil)
			if tc.wantErr {
				d.SetId("123")
				if err := d.Set("repository", "example"); err != nil {
					t.Fatal(err)
				}
			} else {
				d.SetId("example")
				if _, err := resource.Importer.StateContext(t.Context(), d, meta); err != nil {
					t.Fatal(err)
				}
			}
			diags := resource.ReadContext(t.Context(), d, meta)
			if diags.HasError() != tc.wantErr || d.Id() != "123" {
				t.Fatalf("unexpected read result: id=%q diagnostics=%v", d.Id(), diags)
			}
			if !tc.wantErr && d.Get("enabled") != (tc.status == http.StatusNoContent) {
				t.Errorf("unexpected alert state %v after import", d.Get("enabled"))
			}
		})
	}
}
