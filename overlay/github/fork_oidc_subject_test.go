package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestForkRepositoryOIDCSubject(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		config   cty.Value
		want     string
		observed bool
		prefix   string
	}{
		{"opt in", cty.True, "true", true, "repo:lab@1/example@2"},
		{"explicit false", cty.False, "false", false, "repo:lab/example"},
		{"ignored configuration uses planned value", cty.False, "true", true, "repo:lab@1/example@2"},
		{"omitted after refresh", cty.NullVal(cty.Bool), "", true, "repo:lab@1/example@2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const route = "/repos/lab/example/actions/oidc/customization/sub"
			mux := http.NewServeMux()
			var count atomic.Int32
			mux.HandleFunc("PUT "+route, func(w http.ResponseWriter, r *http.Request) {
				var fields map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
					t.Error(err)
				}
				writes := count.Add(1)
				want := tc.want
				if writes == 2 {
					want = ""
				}
				if got := string(fields["use_immutable_subject"]); got != want {
					t.Errorf("write %d sent immutable=%q, want %q", writes, got, want)
				}
				if _, ok := fields["sub_claim_prefix"]; ok || string(fields["use_default"]) != "true" {
					t.Errorf("unexpected template: %s", fields)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			mux.HandleFunc("GET "+route, func(w http.ResponseWriter, _ *http.Request) {
				if err := json.NewEncoder(w).Encode(map[string]any{
					"use_default": true, "use_immutable_subject": tc.observed, "sub_claim_prefix": tc.prefix,
				}); err != nil {
					t.Error(err)
				}
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
			resource := resourceGithubActionsRepositoryOIDCSubjectClaimCustomizationTemplate()
			d := resource.Data(&terraform.InstanceState{
				ID:         "example",
				Attributes: map[string]string{"repository": "example", "use_default": "true", "use_immutable_subject": strconv.FormatBool(tc.observed), "sub_claim_prefix": "repo:old"},
				RawConfig:  cty.ObjectVal(map[string]cty.Value{"use_immutable_subject": tc.config}),
			})
			if err := resourceGithubActionsRepositoryOIDCSubjectClaimCustomizationTemplateCreateOrUpdate(d, meta); err != nil {
				t.Fatal(err)
			}
			if d.Get("use_immutable_subject") != tc.observed || d.Get("sub_claim_prefix") != tc.prefix {
				t.Error("resource did not refresh subject")
			}
			if err := resourceGithubActionsRepositoryOIDCSubjectClaimCustomizationTemplateDelete(d, meta); err != nil {
				t.Fatal(err)
			}
			if writes := count.Load(); writes != 2 {
				t.Fatalf("got %d writes, want update and reset", writes)
			}
			source := dataSourceGithubActionsRepositoryOIDCSubjectClaimCustomizationTemplate()
			data := source.Data(&terraform.InstanceState{Attributes: map[string]string{"name": "example"}})
			if diags := source.ReadContext(t.Context(), data, meta); diags.HasError() {
				t.Fatal(diags)
			}
			if data.Get("use_immutable_subject") != tc.observed || data.Get("sub_claim_prefix") != tc.prefix {
				t.Error("data source did not read subject")
			}
		})
	}
}
