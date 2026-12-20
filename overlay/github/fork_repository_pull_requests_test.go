package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestForkRepositoryPullRequests(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		enabled     cty.Value
		policy      cty.Value
		wantEnabled string
		wantPolicy  string
	}{
		{"disable", cty.False, cty.NullVal(cty.String), "false", ""},
		{"enable", cty.True, cty.StringVal("all"), "true", `"all"`},
		{"restrict", cty.NullVal(cty.Bool), cty.StringVal("collaborators_only"), "", `"collaborators_only"`},
		{"omitted", cty.NullVal(cty.Bool), cty.NullVal(cty.String), "", ""},
		{"unknown", cty.UnknownVal(cty.Bool), cty.UnknownVal(cty.String), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mux := http.NewServeMux()
			mux.HandleFunc("PATCH /repos/lab/example", func(w http.ResponseWriter, r *http.Request) {
				var fields map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
					t.Error(err)
				}
				if got := string(fields["has_pull_requests"]); got != tc.wantEnabled {
					t.Errorf("sent has_pull_requests=%q, want %q", got, tc.wantEnabled)
				}
				if got := string(fields["pull_request_creation_policy"]); got != tc.wantPolicy {
					t.Errorf("sent pull_request_creation_policy=%q, want %q", got, tc.wantPolicy)
				}
				if err := json.NewEncoder(w).Encode(map[string]any{"name": "example", "id": 123}); err != nil {
					t.Error(err)
				}
			})
			mux.HandleFunc("GET /repos/lab/example", func(w http.ResponseWriter, _ *http.Request) {
				if err := json.NewEncoder(w).Encode(map[string]any{
					"id": 123, "name": "example", "has_pull_requests": false, "pull_request_creation_policy": "collaborators_only",
				}); err != nil {
					t.Error(err)
				}
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			resource := resourceGithubRepository()
			d := resource.Data(&terraform.InstanceState{
				ID: "example",
				Attributes: map[string]string{
					"name": "example", "has_pull_requests": "true", "pull_request_creation_policy": "all",
				},
				RawConfig: cty.ObjectVal(map[string]cty.Value{
					"has_pull_requests": tc.enabled, "pull_request_creation_policy": tc.policy,
				}),
			})
			if diags := resource.UpdateContext(t.Context(), d, meta); diags.HasError() {
				t.Fatal(diags)
			}
			if got := d.Get("has_pull_requests"); got != false {
				t.Errorf("unexpected has_pull_requests after refresh: %v", got)
			}
			if got := d.Get("pull_request_creation_policy"); got != "collaborators_only" {
				t.Errorf("unexpected policy after refresh: %v", got)
			}
		})
	}
}

func TestForkRepositoryPullRequestPolicyValidation(t *testing.T) {
	t.Parallel()

	validate := resourceGithubRepository().Schema["pull_request_creation_policy"].ValidateDiagFunc
	for _, value := range []string{"all", "collaborators_only"} {
		if diags := validate(value, nil); diags.HasError() {
			t.Errorf("rejected valid policy %q: %v", value, diags)
		}
	}
	if !validate("invalid", nil).HasError() {
		t.Error("accepted invalid policy")
	}
}

func TestForkRepositoryPullRequestsOnArchive(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /repos/lab/example", func(w http.ResponseWriter, r *http.Request) {
		var fields map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
		}
		if string(fields["archived"]) != "true" || fields["has_pull_requests"] != nil || fields["pull_request_creation_policy"] != nil {
			t.Error("archive should preserve unconfigured pull request settings")
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"name": "example", "archived": true}); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("GET /repos/lab/example", func(w http.ResponseWriter, _ *http.Request) {
		if err := json.NewEncoder(w).Encode(map[string]any{"name": "example", "id": 123, "archived": true}); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
	resource := resourceGithubRepository()
	d := resource.Data(&terraform.InstanceState{
		ID: "example",
		Attributes: map[string]string{
			"name": "example", "archive_on_destroy": "true",
			"has_pull_requests": "false", "pull_request_creation_policy": "collaborators_only",
		},
	})
	if diags := resource.DeleteContext(t.Context(), d, meta); diags.HasError() {
		t.Fatal(diags)
	}
	if diags := resource.ReadContext(t.Context(), d, meta); diags.HasError() {
		t.Fatal(diags)
	}
	if d.Get("has_pull_requests") != false || d.Get("pull_request_creation_policy") != "collaborators_only" {
		t.Error("refresh discarded pull request settings omitted by GitHub")
	}
}
