package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestForkSHAPinning(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		raw  cty.Value
		want string
	}{
		{"disable", cty.False, "false"},
		{"enable", cty.True, "true"},
		{"omitted", cty.NullVal(cty.Bool), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mux := http.NewServeMux()
			mux.HandleFunc("PUT /repos/lab/example/actions/permissions", func(w http.ResponseWriter, r *http.Request) {
				var fields map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
					t.Error(err)
				}
				if got := string(fields["sha_pinning_required"]); got != tc.want {
					t.Errorf("sent sha_pinning_required=%q, want %q", got, tc.want)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			mux.HandleFunc("GET /repos/lab/example/actions/permissions", func(w http.ResponseWriter, _ *http.Request) {
				if err := json.NewEncoder(w).Encode(map[string]any{
					"enabled": true, "allowed_actions": "all", "sha_pinning_required": tc.want != "false",
				}); err != nil {
					t.Error(err)
				}
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			resource := resourceGithubActionsRepositoryPermissions()
			d := resource.Data(&terraform.InstanceState{
				ID: "example",
				Attributes: map[string]string{
					"repository": "example", "enabled": "true", "allowed_actions": "all", "sha_pinning_required": "true",
				},
				RawConfig: cty.ObjectVal(map[string]cty.Value{"sha_pinning_required": tc.raw}),
			})
			if err := resourceGithubActionsRepositoryPermissionsCreateOrUpdate(d, meta); err != nil {
				t.Fatal(err)
			}
			if got := d.Get("sha_pinning_required"); got != (tc.want != "false") {
				t.Errorf("unexpected policy after refresh: %v", got)
			}
		})
	}
}
