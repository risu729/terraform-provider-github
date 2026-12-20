package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestForkWorkflowAccessImport(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/lab/example/actions/permissions/access", func(w http.ResponseWriter, _ *http.Request) {
		if err := json.NewEncoder(w).Encode(map[string]string{"access_level": "none"}); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	meta := &Owner{name: "lab", v3client: mustCreateTestGitHubClient(t, server.URL+"/")}
	resource := resourceGithubActionsRepositoryAccessLevel()
	d := schema.TestResourceDataRaw(t, resource.Schema, nil)
	d.SetId("example")
	if _, err := resource.Importer.StateContext(t.Context(), d, meta); err != nil {
		t.Fatal(err)
	}
	if err := resourceGithubActionsRepositoryAccessLevelRead(d, meta); err != nil {
		t.Fatal(err)
	}
	if d.Get("repository") != "example" || d.Get("access_level") != "none" {
		t.Errorf("incomplete import: repository=%v access_level=%v", d.Get("repository"), d.Get("access_level"))
	}
}
