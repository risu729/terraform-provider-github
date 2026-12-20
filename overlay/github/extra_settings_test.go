// SPDX-License-Identifier: MIT

package github

import (
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type settingCall struct {
	method, path, body string
	status             int
	response           string
}

func settingRead(path, value string) settingCall {
	return settingCall{method: http.MethodGet, path: path, status: http.StatusOK, response: value}
}

func settingOwner(t *testing.T, calls ...settingCall) *Owner {
	t.Helper()
	var count atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := count.Add(1) - 1
		if index >= int64(len(calls)) {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		want := calls[index]
		path := "/repos/lab/sample" + want.path
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if r.Method != want.method || r.URL.RequestURI() != path || strings.TrimSpace(string(body)) != want.body {
			t.Errorf("call %d: got %s %s %s, want %s %s %s", index, r.Method, r.URL, body, want.method, path, want.body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(want.status)
		if want.response != "" {
			if _, err := io.WriteString(w, want.response); err != nil {
				t.Errorf("send response: %v", err)
			}
		}
	}))
	t.Cleanup(func() {
		server.Close()
		if n := count.Load(); n != int64(len(calls)) {
			t.Errorf("got %d calls, want %d", n, len(calls))
		}
	})
	base := server.URL + "/"
	client, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&base, nil))
	if err != nil {
		t.Fatal(err)
	}
	return &Owner{name: "lab", v3client: client}
}

func checkSettingResult(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
}

func TestForkSettingSchema(t *testing.T) {
	p := NewProvider("test", "test")()
	for name := range extraResources() {
		if p.ResourcesMap[name] == nil {
			t.Fatalf("missing provider resource %s", name)
		}
	}
	if err := p.InternalValidate(); err != nil {
		t.Fatal(err)
	}
}

const (
	sampleRepo    = `{"id":123,"archived":false,"private":false}`
	archiveRepo   = `{"id":123,"archived":true,"private":false}`
	immutablePath = "/immutable-releases"
	reportingPath = "/private-vulnerability-reporting"
	retentionPath = "/actions/permissions/artifact-and-log-retention"
	approvalPath  = "/actions/permissions/fork-pr-contributor-approval"
	workflowsPath = "/actions/permissions/fork-pr-workflows-private-repos"
	immutableOff  = `{"enabled":false,"enforced_by_owner":false}`
	immutableOn   = `{"enabled":true,"enforced_by_owner":false}`
	reportingOff  = `{"enabled":false}`
	reportingOn   = `{"enabled":true}`
	retention90   = `{"days":90,"maximum_allowed_days":90}`
	workflowsOff  = `{"run_workflows_from_fork_pull_requests":false,"send_write_tokens_to_workflows":false,"send_secrets_and_variables":false,"require_approval_for_fork_pr_workflows":false}`
)

func TestForkSettingLifecycle(t *testing.T) {
	for _, tc := range []struct {
		setting                           repoSetting
		path, before, method, body, after string
		desired, computed                 settingValues
	}{
		{
			immutableReleases(), immutablePath, immutableOff, http.MethodPut, "", immutableOn,
			settingValues{"enabled": true},
			settingValues{"enforced_by_owner": false},
		},
		{
			immutableReleases(), immutablePath, immutableOn, http.MethodDelete, "", immutableOff,
			settingValues{"enabled": false},
			settingValues{"enforced_by_owner": false},
		},
		{
			privateReporting(), reportingPath, reportingOff, http.MethodPut, "", reportingOn,
			settingValues{"enabled": true},
			nil,
		},
		{
			privateReporting(), reportingPath, reportingOn, http.MethodDelete, "", reportingOff,
			settingValues{"enabled": false},
			nil,
		},
		{
			artifactRetention(), retentionPath, retention90, http.MethodPut, `{"days":30}`, `{"days":30,"maximum_allowed_days":90}`,
			settingValues{"days": 30},
			settingValues{"maximum_allowed_days": 90},
		},
		{
			forkApproval(), approvalPath, `{"approval_policy":"first_time_contributors"}`, http.MethodPut, `{"approval_policy":"all_external_contributors"}`, `{"approval_policy":"all_external_contributors"}`,
			settingValues{"approval_policy": "all_external_contributors"},
			nil,
		},
		{
			privateForkWorkflows(), workflowsPath, `{"run_workflows_from_fork_pull_requests":true,"send_write_tokens_to_workflows":true,"send_secrets_and_variables":true,"require_approval_for_fork_pr_workflows":true}`, http.MethodPut, workflowsOff, workflowsOff,
			settingValues{runForks: false, sendTokens: false, sendSecrets: false, approveRuns: false},
			nil,
		},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			res := tc.setting.resource()
			repo := settingRead("", sampleRepo)
			refreshed := settingRead(tc.path, tc.after)
			owner := settingOwner(t,
				repo, settingRead(tc.path, tc.before),
				settingCall{method: tc.method, path: tc.path, body: tc.body, status: http.StatusNoContent}, refreshed,
				repo, refreshed, // A matching update should send no mutation.
				repo, refreshed, // Import, then refresh and remove from state.
			)
			args := maps.Clone(tc.desired)
			args["repository"] = "sample"
			d := schema.TestResourceDataRaw(t, res.Schema, args)
			checkSettingResult(t, res.CreateContext(t.Context(), d, owner))
			checkSettingResult(t, res.UpdateContext(t.Context(), d, owner))
			imported := schema.TestResourceDataRaw(t, res.Schema, nil)
			imported.SetId("sample")
			states, err := res.Importer.StateContext(t.Context(), imported, owner)
			if err != nil || len(states) != 1 || states[0] != imported {
				t.Fatalf("import: %v, %v", states, err)
			}
			checkSettingResult(t, res.ReadContext(t.Context(), imported, owner))
			args["repository_id"] = 123
			maps.Copy(args, tc.computed)
			for _, data := range []*schema.ResourceData{d, imported} {
				if data.Id() != "123" {
					t.Errorf("unexpected ID %q", data.Id())
				}
				for key, want := range args {
					if got := data.Get(key); got != want {
						t.Errorf("%s: got %v, want %v", key, got, want)
					}
				}
			}
			checkSettingResult(t, res.DeleteContext(t.Context(), imported, owner))
			if imported.Id() != "" {
				t.Error("binding not removed")
			}
		})
	}
}

func TestForkSettingReadError(t *testing.T) {
	for _, tc := range []struct {
		setting repoSetting
		path    string
	}{
		{immutableReleases(), immutablePath},
		{privateReporting(), reportingPath},
		{artifactRetention(), retentionPath},
		{forkApproval(), approvalPath},
		{privateForkWorkflows(), workflowsPath},
	} {
		t.Run(tc.path, func(t *testing.T) {
			res := tc.setting.resource()
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{"repository": "sample"})
			repo := settingRead("", sampleRepo)
			missing := settingCall{method: http.MethodGet, path: tc.path, status: http.StatusNotFound, response: `{"message":"Not Found"}`}
			owner := settingOwner(t, repo, missing, missing, repo, missing)
			if !res.CreateContext(t.Context(), d, owner).HasError() || d.Id() != "" {
				t.Fatal("created setting after failed GET")
			}
			d.SetId("123")
			if !res.ReadContext(t.Context(), d, owner).HasError() || d.Id() != "123" {
				t.Fatal("dropped binding after failed GET")
			}
			if !res.UpdateContext(t.Context(), d, owner).HasError() || d.Id() != "123" {
				t.Fatal("updated setting after failed GET")
			}
		})
	}
}

func TestForkSettingRejectUnsafeWrite(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setting repoSetting
		desired settingValues
		calls   []settingCall
	}{
		{
			"changed identity", immutableReleases(),
			settingValues{"enabled": true},
			[]settingCall{settingRead("", `{"id":456}`)},
		},
		{
			"missing ID", immutableReleases(),
			settingValues{"enabled": true},
			[]settingCall{settingRead("", `{}`)},
		},
		{
			"archived", immutableReleases(),
			settingValues{"enabled": true},
			[]settingCall{settingRead("", archiveRepo), settingRead(immutablePath, immutableOff)},
		},
		{
			"enforced", immutableReleases(),
			settingValues{"enabled": false},
			[]settingCall{settingRead("", sampleRepo), settingRead(immutablePath, `{"enabled":true,"enforced_by_owner":true}`)},
		},
		{
			"missing immutable status", immutableReleases(),
			settingValues{"enabled": true},
			[]settingCall{settingRead("", sampleRepo), settingRead(immutablePath, `{"enforced_by_owner":false}`)},
		},
		{
			"above current maximum", artifactRetention(),
			settingValues{"days": 91},
			[]settingCall{settingRead("", sampleRepo), settingRead(retentionPath, retention90)},
		},
		{
			"missing retention limit", artifactRetention(),
			settingValues{"days": 30},
			[]settingCall{settingRead("", sampleRepo), settingRead(retentionPath, `{"days":90}`)},
		},
		{
			"missing approval policy", forkApproval(),
			settingValues{"approval_policy": "first_time_contributors"},
			[]settingCall{settingRead("", sampleRepo), settingRead(approvalPath, `{}`)},
		},
		{
			"missing private fork permissions", privateForkWorkflows(),
			settingValues{runForks: true},
			[]settingCall{settingRead("", sampleRepo), settingRead(workflowsPath, `{"run_workflows_from_fork_pull_requests":false}`)},
		},
		{
			"expose credentials on disabled workflows", privateForkWorkflows(),
			settingValues{runForks: false, sendTokens: true},
			[]settingCall{settingRead("", sampleRepo), settingRead(workflowsPath, workflowsOff)},
		},
		{
			"failed update", privateReporting(),
			settingValues{"enabled": true},
			[]settingCall{
				settingRead("", sampleRepo), settingRead(reportingPath, reportingOff),
				{method: http.MethodPut, path: reportingPath, status: http.StatusForbidden, response: `{"message":"Forbidden"}`},
			},
		},
		{
			"unexpected readback", privateReporting(),
			settingValues{"enabled": true},
			[]settingCall{
				settingRead("", sampleRepo), settingRead(reportingPath, reportingOff),
				{method: http.MethodPut, path: reportingPath, status: http.StatusNoContent},
				settingRead(reportingPath, reportingOff),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tc.setting.resource()
			tc.desired["repository"] = "sample"
			d := schema.TestResourceDataRaw(t, res.Schema, tc.desired)
			d.SetId("123")
			owner := settingOwner(t, tc.calls...)
			if !res.UpdateContext(t.Context(), d, owner).HasError() || d.Id() != "123" {
				t.Fatal("expected error and unchanged ID")
			}
		})
	}
}

func TestForkSettingValidation(t *testing.T) {
	for _, tc := range []struct {
		field          *schema.Schema
		valid, invalid any
	}{
		{artifactRetention().fields["days"], 1, 0},
		{artifactRetention().fields["days"], 400, 401},
		{forkApproval().fields["approval_policy"], "first_time_contributors_new_to_github", "everyone"},
		{immutableReleases().resource().Schema["repository"], "repo-example.org", "owner/repo"},
	} {
		if tc.field.ValidateDiagFunc(tc.valid, nil).HasError() || !tc.field.ValidateDiagFunc(tc.invalid, nil).HasError() {
			t.Errorf("expected %v to be valid and %v to be invalid", tc.valid, tc.invalid)
		}
	}
}

func TestForkSettingEligibility(t *testing.T) {
	const privateRepo = `{"id":123,"private":true}`
	reporting := settingCall{method: http.MethodGet, path: reportingPath, status: http.StatusUnprocessableEntity, response: `{"message":"Repository must be public and not archived"}`}
	approval := settingCall{method: http.MethodGet, path: approvalPath, status: http.StatusUnprocessableEntity, response: `{"message":"Validation Failed","errors":"Fork PR approval is not allowed for private repositories."}`}
	workflows := settingCall{method: http.MethodGet, path: workflowsPath, status: http.StatusUnprocessableEntity, response: `{"message":"Fork PR workflow settings is not allowed for public repositories."}`}
	for _, tc := range []struct {
		name        string
		setting     repoSetting
		unavailable settingCall
		repo        string
		forget      bool
	}{
		{"archive", privateReporting(), reporting, archiveRepo, true},
		{"private", privateReporting(), reporting, privateRepo, true},
		{"still eligible", privateReporting(), reporting, sampleRepo, false},
		{"different archive", privateReporting(), reporting, `{"id":456,"archived":true}`, false},
		{"approval private", forkApproval(), approval, privateRepo, true},
		{"approval public", forkApproval(), approval, sampleRepo, false},
		{"workflows private", privateForkWorkflows(), workflows, privateRepo, false},
		{"workflows public", privateForkWorkflows(), workflows, sampleRepo, true},
		{"unknown visibility", privateForkWorkflows(), workflows, `{"id":123}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tc.setting.resource()
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{"repository": "sample"})
			d.SetId("123")
			owner := settingOwner(t, tc.unavailable, settingRead("", tc.repo))
			diags := res.ReadContext(t.Context(), d, owner)
			if diags.HasError() == tc.forget || (d.Id() == "") != tc.forget {
				t.Fatalf("unexpected result: ID %q, diagnostics %v", d.Id(), diags)
			}
		})
	}
}
