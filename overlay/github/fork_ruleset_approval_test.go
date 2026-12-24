package github

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// With zero required approvals, require_extra_approval_for_unattributed_changes stayed
// true after updates that omitted it. The provider has no attribute for it, and go-github
// v94 always sends the field in pull request rules. Refresh a ruleset where it is on, plan
// and apply a change to another setting, and reject a write of false.
func TestForkRulesetExtraApproval(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, approvals string }{
		{"no required approvals", "0"},
		{"one required approval", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const field = "require_extra_approval_for_unattributed_changes"
			ruleset := `{"id":7,"name":"main","target":"branch","enforcement":"active","rules":[{"type":"pull_request","parameters":{` +
				`"allowed_merge_methods":["squash"],"dismiss_stale_reviews_on_push":true,"require_code_owner_review":false,` +
				`"require_last_push_approval":false,"required_approving_review_count":` + tc.approvals + `,` +
				`"required_review_thread_resolution":true,"required_reviewers":[],"` + field + `":true}}]}`
			respond := func(w http.ResponseWriter, body string) {
				if _, err := io.WriteString(w, body); err != nil {
					t.Error(err)
				}
			}
			var writes atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("GET /repos/lab/example", func(w http.ResponseWriter, _ *http.Request) {
				respond(w, `{"id":1,"name":"example","archived":false}`)
			})
			mux.HandleFunc("GET /repos/lab/example/rulesets/7", func(w http.ResponseWriter, _ *http.Request) {
				respond(w, ruleset)
			})
			mux.HandleFunc("PUT /repos/lab/example/rulesets/7", func(w http.ResponseWriter, r *http.Request) {
				writes.Add(1)
				var body struct {
					Enforcement string `json:"enforcement"`
					Rules       []struct {
						Type       string                     `json:"type"`
						Parameters map[string]json.RawMessage `json:"parameters"`
					} `json:"rules"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Enforcement != "disabled" || len(body.Rules) != 1 || body.Rules[0].Type != "pull_request" {
					t.Errorf("unexpected ruleset update: %+v", body)
				} else {
					parameters := body.Rules[0].Parameters
					if got := string(parameters["required_approving_review_count"]); got != tc.approvals {
						t.Errorf("sent %s required approvals, want %s", got, tc.approvals)
					}
					if got, sent := parameters[field]; sent && string(got) != "true" {
						t.Errorf("sent %s=%s for a ruleset where it is true", field, got)
					}
				}
				respond(w, ruleset)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			resource := resourceGithubRepositoryRuleset()
			d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{"repository": "example"})
			d.SetId("7")
			if diags := resource.ReadContext(t.Context(), d, meta); diags.HasError() {
				t.Fatal(diags)
			}
			config := terraform.NewResourceConfigRaw(map[string]any{
				"repository": "example", "name": "main", "target": "branch", "enforcement": "disabled",
				"rules": []any{map[string]any{"pull_request": []any{map[string]any{
					"allowed_merge_methods": []any{"squash"}, "dismiss_stale_reviews_on_push": true,
					"required_approving_review_count": tc.approvals, "required_review_thread_resolution": true,
				}}}},
			})
			plan, err := resource.Diff(t.Context(), d.State(), config, meta)
			if err != nil {
				t.Fatal(err)
			}
			if _, diags := resource.Apply(t.Context(), d.State(), plan, meta); diags.HasError() {
				t.Fatal(diags)
			}
			if got := writes.Load(); got != 1 {
				t.Fatalf("got %d ruleset writes, want 1", got)
			}
		})
	}
}
