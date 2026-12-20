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

func TestForkWorkflowAccessRefreshAfterPublication(t *testing.T) {
	t.Parallel()

	const path = "/actions/permissions/access"
	unavailable := settingCall{method: http.MethodGet, path: path, status: http.StatusUnprocessableEntity, response: `{"message":"Validation Failed"}`}
	for _, tc := range []struct {
		name   string
		calls  []settingCall
		forget bool
	}{
		{"public", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"Lab/Sample","visibility":"public","private":false}`)}, true},
		{"private", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"lab/sample","visibility":"private","private":true}`)}, false},
		{"internal", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"lab/sample","visibility":"internal","private":false}`)}, false},
		{"renamed", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"lab/other","visibility":"public","private":false}`)}, false},
		{"transferred", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"other/sample","visibility":"public","private":false}`)}, false},
		{"incomplete", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"lab/sample","visibility":"public"}`)}, false},
		{"inconsistent", []settingCall{unavailable, settingRead("", `{"id":123,"full_name":"lab/sample","visibility":"public","private":true}`)}, false},
		{"missing ID", []settingCall{unavailable, settingRead("", `{"full_name":"lab/sample","visibility":"public","private":false}`)}, false},
		{"lookup failed", []settingCall{unavailable, {method: http.MethodGet, status: http.StatusForbidden}}, false},
		{"forbidden", []settingCall{{method: http.MethodGet, path: path, status: http.StatusForbidden}}, false},
		{"missing", []settingCall{{method: http.MethodGet, path: path, status: http.StatusNotFound}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resource := resourceGithubActionsRepositoryAccessLevel()
			d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{"repository": "sample", "access_level": "user"})
			d.SetId("sample")
			err := resourceGithubActionsRepositoryAccessLevelRead(d, settingOwner(t, tc.calls...))
			if tc.forget {
				if err != nil || d.Id() != "" {
					t.Fatalf("expected obsolete policy to leave state, got ID %q and error %v", d.Id(), err)
				}
			} else if err == nil || d.Id() != "sample" {
				t.Fatalf("expected error and unchanged ID, got ID %q and error %v", d.Id(), err)
			}
		})
	}

	for _, name := range []string{"", "other"} {
		t.Run("unverified binding/"+name, func(t *testing.T) {
			t.Parallel()

			resource := resourceGithubActionsRepositoryAccessLevel()
			d := schema.TestResourceDataRaw(t, resource.Schema, map[string]any{"repository": name})
			d.SetId("sample")
			if err := resourceGithubActionsRepositoryAccessLevelRead(d, settingOwner(t, unavailable)); err == nil || d.Id() != "sample" {
				t.Fatalf("expected error and unchanged ID, got ID %q and error %v", d.Id(), err)
			}
		})
	}
}
