// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strconv"

	"github.com/google/go-github/v88/github"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// Register singleton settings separately from github_repository. Their
// endpoints have no corresponding repository fields to update in a PATCH.
func extraResources() map[string]*schema.Resource {
	return map[string]*schema.Resource{
		"github_repository_immutable_releases":                   immutableReleases().resource(),
		"github_repository_private_vulnerability_reporting":      privateReporting().resource(),
		"github_actions_repository_artifact_and_log_retention":   artifactRetention().resource(),
		"github_actions_repository_fork_pr_contributor_approval": forkApproval().resource(),
		"github_actions_repository_private_fork_workflows":       privateForkWorkflows().resource(),
	}
}

type settingRepo struct {
	client *github.Client
	owner  string
	name   string
}

// All values are scalar. Computed values participate in validation and state
// refresh but are never sent in requests.
type settingValues map[string]any

type repoSetting struct {
	description string
	fields      map[string]*schema.Schema
	ineligible  func(*github.Repository) bool
	get         func(context.Context, settingRepo) (settingValues, error)
	put         func(context.Context, settingRepo, *schema.ResourceData, settingValues) error
}

var repositoryNamePattern = regexp.MustCompile("^[A-Za-z0-9._-]{1,100}$")

func (s repoSetting) resource() *schema.Resource {
	fields := map[string]*schema.Schema{
		"repository": {
			Type: schema.TypeString, Required: true,
			Description:      "Repository name under the configured owner.",
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringMatch(repositoryNamePattern, "Expected a repository name without the owner.")),
		},
		"repository_id": {
			Type: schema.TypeInt, Computed: true,
			Description: "GitHub repository ID.",
		},
	}
	maps.Copy(fields, s.fields)
	return &schema.Resource{
		Description:   s.description + " Import by repository name. Removing the resource leaves the GitHub setting unchanged.",
		Schema:        fields,
		CustomizeDiff: diffRepository,
		Importer:      &schema.ResourceImporter{StateContext: importRepoSetting},
		CreateContext: s.apply,
		ReadContext:   s.refresh,
		UpdateContext: s.apply,
		DeleteContext: func(_ context.Context, d *schema.ResourceData, _ any) diag.Diagnostics {
			d.SetId("")
			return nil
		},
	}
}

func settingsTarget(d *schema.ResourceData, m any) (settingRepo, error) {
	meta, ok := m.(*Owner)
	if !ok || meta == nil || meta.v3client == nil || meta.name == "" {
		return settingRepo{}, errors.New("configure a GitHub owner and client")
	}
	name, ok := d.Get("repository").(string)
	if !ok || !repositoryNamePattern.MatchString(name) || name == "." || name == ".." {
		return settingRepo{}, errors.New("expected a repository name without the owner")
	}
	return settingRepo{client: meta.v3client, owner: meta.name, name: name}, nil
}

// Resolve identity during import and just before writing. Avoid an additional
// repository GET per setting on every refresh.
func (r settingRepo) identify(ctx context.Context, d *schema.ResourceData) (*github.Repository, error) {
	repo, _, err := r.client.Repositories.Get(ctx, r.owner, r.name)
	if err != nil {
		return nil, fmt.Errorf("resolve repository identity: %w", err)
	}
	if repo.GetID() <= 0 {
		return nil, errors.New("missing repository ID")
	}
	if id := d.Id(); id != "" && id != strconv.FormatInt(repo.GetID(), 10) {
		return nil, errors.New("repository identity changed")
	}
	if err := d.Set("repository_id", int(repo.GetID())); err != nil {
		return nil, fmt.Errorf("record repository ID: %w", err)
	}
	return repo, nil
}

func importRepoSetting(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	if err := d.Set("repository", d.Id()); err != nil {
		return nil, fmt.Errorf("record repository name: %w", err)
	}
	r, err := settingsTarget(d, m)
	if err != nil {
		return nil, err
	}
	d.SetId("")
	repo, err := r.identify(ctx, d)
	if err != nil {
		return nil, err
	}
	d.SetId(strconv.FormatInt(repo.GetID(), 10))
	return []*schema.ResourceData{d}, nil
}

func (s repoSetting) refresh(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	r, err := settingsTarget(d, m)
	if err != nil {
		return diag.FromErr(err)
	}
	values, err := s.get(ctx, r)
	// When archiving or changing visibility, GitHub can reject reads of a
	// previously manageable setting. Confirm the same repository is now
	// ineligible before removing its binding. Never suppress a 404.
	if response, ok := errors.AsType[*github.ErrorResponse](err); ok && s.ineligible != nil && d.Id() != "" && response.Response != nil && response.Response.StatusCode == http.StatusUnprocessableEntity {
		repo, lookupErr := r.identify(ctx, d)
		if lookupErr != nil {
			return diag.FromErr(lookupErr)
		}
		if s.ineligible(repo) {
			d.SetId("")
			return nil
		}
	}
	if err != nil {
		return diag.FromErr(err)
	}
	return values.record(d)
}

func (values settingValues) record(d *schema.ResourceData) diag.Diagnostics {
	for key, value := range values {
		if err := d.Set(key, value); err != nil {
			return diag.FromErr(err)
		}
	}
	return nil
}

func (s repoSetting) matches(d *schema.ResourceData, values settingValues) bool {
	for key, field := range s.fields {
		if field.Required && d.Get(key) != values[key] {
			return false
		}
	}
	return true
}

func (s repoSetting) apply(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	r, err := settingsTarget(d, m)
	if err != nil {
		return diag.FromErr(err)
	}
	repo, err := r.identify(ctx, d)
	if err != nil {
		return diag.FromErr(err)
	}
	// A 404 can mean insufficient access. Never infer a disabled or absent
	// setting from an API error, even during creation.
	current, err := s.get(ctx, r)
	if err != nil {
		return diag.FromErr(err)
	}
	if !s.matches(d, current) {
		if repo.GetArchived() {
			return diag.Errorf("cannot change settings on an archived repository")
		}
		if err := s.put(ctx, r, d, current); err != nil {
			return diag.FromErr(err)
		}
		d.SetId(strconv.FormatInt(repo.GetID(), 10))
		current, err = s.get(ctx, r)
		if err != nil {
			return diag.FromErr(err)
		}
		if !s.matches(d, current) {
			return diag.Errorf("GitHub did not return the requested setting after update")
		}
	}
	d.SetId(strconv.FormatInt(repo.GetID(), 10))
	return current.record(d)
}
