// SPDX-License-Identifier: MIT
// Based on integrations/terraform-provider-github PRs 2969 and 3701.

package github

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/go-github/v88/github"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func requiredSwitch(description string) *schema.Schema {
	return &schema.Schema{Type: schema.TypeBool, Required: true, Description: description}
}

func immutableReleases() repoSetting {
	return repoSetting{
		description: "Manages immutable releases.",
		fields: map[string]*schema.Schema{
			"enabled":           requiredSwitch("Whether published releases are immutable."),
			"enforced_by_owner": {Type: schema.TypeBool, Computed: true, Description: "Whether the owner enforces immutability."},
		},
		get: func(ctx context.Context, r settingRepo) (settingValues, error) {
			v, _, err := r.client.Repositories.AreImmutableReleasesEnabled(ctx, r.owner, r.name)
			if err != nil {
				return nil, fmt.Errorf("read release immutability: %w", err)
			}
			if v == nil || v.Enabled == nil || v.EnforcedByOwner == nil {
				return nil, errors.New("incomplete immutable releases response")
			}
			return settingValues{"enabled": v.GetEnabled(), "enforced_by_owner": v.GetEnforcedByOwner()}, nil
		},
		put: func(ctx context.Context, r settingRepo, d *schema.ResourceData, current settingValues) error {
			if current["enforced_by_owner"] == true {
				return errors.New("owner enforces immutable releases")
			}
			var err error
			if d.Get("enabled") == true {
				_, err = r.client.Repositories.EnableImmutableReleases(ctx, r.owner, r.name)
			} else {
				_, err = r.client.Repositories.DisableImmutableReleases(ctx, r.owner, r.name)
			}
			if err != nil {
				return fmt.Errorf("change release immutability: %w", err)
			}
			return nil
		},
	}
}

func privateReporting() repoSetting {
	return repoSetting{
		description: "Manages private vulnerability reporting on public repositories.",
		ineligible:  func(repo *github.Repository) bool { return repo.GetArchived() || repo.GetPrivate() },
		fields: map[string]*schema.Schema{
			"enabled": requiredSwitch("Whether researchers can report a vulnerability privately."),
		},
		get: func(ctx context.Context, r settingRepo) (settingValues, error) {
			enabled, _, err := r.client.Repositories.IsPrivateReportingEnabled(ctx, r.owner, r.name)
			if err != nil {
				return nil, fmt.Errorf("read private vulnerability reporting: %w", err)
			}
			return settingValues{"enabled": enabled}, nil
		},
		put: func(ctx context.Context, r settingRepo, d *schema.ResourceData, _ settingValues) error {
			var err error
			if d.Get("enabled") == true {
				_, err = r.client.Repositories.EnablePrivateReporting(ctx, r.owner, r.name)
			} else {
				_, err = r.client.Repositories.DisablePrivateReporting(ctx, r.owner, r.name)
			}
			if err != nil {
				return fmt.Errorf("change private vulnerability reporting: %w", err)
			}
			return nil
		},
	}
}
