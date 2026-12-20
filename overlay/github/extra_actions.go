// SPDX-License-Identifier: MIT
// Based on integrations/terraform-provider-github PRs 3600 and 3726.

package github

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/go-github/v88/github"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func artifactRetention() repoSetting {
	return repoSetting{
		description: "Manages retention of GitHub Actions artifacts and logs.",
		fields: map[string]*schema.Schema{
			"days": {
				Type: schema.TypeInt, Required: true,
				Description:      "Retention in days, subject to the repository limit.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(1, 400)),
			},
			"maximum_allowed_days": {Type: schema.TypeInt, Computed: true, Description: "Maximum retention allowed on this repository."},
		},
		get: func(ctx context.Context, r settingRepo) (settingValues, error) {
			v, _, err := r.client.Repositories.GetArtifactAndLogRetentionPeriod(ctx, r.owner, r.name)
			if err != nil {
				return nil, fmt.Errorf("read artifact and log retention: %w", err)
			}
			if v == nil || v.GetDays() <= 0 || v.GetMaximumAllowedDays() <= 0 {
				return nil, errors.New("incomplete artifact retention response")
			}
			return settingValues{"days": v.GetDays(), "maximum_allowed_days": v.GetMaximumAllowedDays()}, nil
		},
		put: func(ctx context.Context, r settingRepo, d *schema.ResourceData, current settingValues) error {
			days, ok := d.Get("days").(int)
			limit, known := current["maximum_allowed_days"].(int)
			if !ok || !known || days <= 0 || days > limit {
				return errors.New("requested retention outside repository limits")
			}
			_, err := r.client.Repositories.UpdateArtifactAndLogRetentionPeriod(ctx, r.owner, r.name, github.ArtifactPeriodOpt{Days: &days})
			if err != nil {
				return fmt.Errorf("change artifact and log retention: %w", err)
			}
			return nil
		},
	}
}

func forkApproval() repoSetting {
	return repoSetting{
		description: "Manages workflow run approval for pull requests from public forks.",
		ineligible:  func(repo *github.Repository) bool { return repo.GetPrivate() },
		fields: map[string]*schema.Schema{
			"approval_policy": {
				Type: schema.TypeString, Required: true,
				Description: "Contributors who need approval before running workflows.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					"first_time_contributors_new_to_github", "first_time_contributors", "all_external_contributors",
				}, false)),
			},
		},
		get: func(ctx context.Context, r settingRepo) (settingValues, error) {
			v, _, err := r.client.Actions.GetForkPRContributorApprovalPermissions(ctx, r.owner, r.name)
			if err != nil {
				return nil, fmt.Errorf("read fork contributor approval: %w", err)
			}
			if v == nil || v.ApprovalPolicy == "" {
				return nil, errors.New("missing fork contributor approval policy")
			}
			return settingValues{"approval_policy": v.ApprovalPolicy}, nil
		},
		put: func(ctx context.Context, r settingRepo, d *schema.ResourceData, _ settingValues) error {
			policy, ok := d.Get("approval_policy").(string)
			if !ok || policy == "" {
				return errors.New("expected a fork contributor approval policy")
			}
			_, err := r.client.Actions.UpdateForkPRContributorApprovalPermissions(ctx, r.owner, r.name, github.ContributorApprovalPermissions{ApprovalPolicy: policy})
			if err != nil {
				return fmt.Errorf("change fork contributor approval: %w", err)
			}
			return nil
		},
	}
}

const (
	runForks    = "run_workflows_from_fork_pull_requests"
	sendTokens  = "send_write_tokens_to_workflows"
	sendSecrets = "send_secrets_and_variables"
	approveRuns = "require_approval_for_fork_pr_workflows"
)

func privateForkWorkflows() repoSetting {
	return repoSetting{
		description: "Manages workflow permissions for fork pull requests on private repositories.",
		ineligible:  func(repo *github.Repository) bool { return repo.Private != nil && !repo.GetPrivate() },
		fields: map[string]*schema.Schema{
			runForks:    requiredSwitch("Allow workflow runs from fork pull requests."),
			sendTokens:  requiredSwitch("Send write tokens to these workflows."),
			sendSecrets: requiredSwitch("Send secrets and variables to these workflows."),
			approveRuns: requiredSwitch("Require approval for these workflows."),
		},
		get: func(ctx context.Context, r settingRepo) (settingValues, error) {
			v, _, err := r.client.Repositories.GetPrivateRepoForkPRWorkflowSettings(ctx, r.owner, r.name)
			if err != nil {
				return nil, fmt.Errorf("read private fork workflows: %w", err)
			}
			if v == nil || v.RunWorkflowsFromForkPullRequests == nil || v.SendWriteTokensToWorkflows == nil || v.SendSecretsAndVariables == nil || v.RequireApprovalForForkPRWorkflows == nil {
				return nil, errors.New("incomplete private fork workflow permissions response")
			}
			return settingValues{
				runForks:    v.GetRunWorkflowsFromForkPullRequests(),
				sendTokens:  v.GetSendWriteTokensToWorkflows(),
				sendSecrets: v.GetSendSecretsAndVariables(),
				approveRuns: v.GetRequireApprovalForForkPRWorkflows(),
			}, nil
		},
		put: func(ctx context.Context, r settingRepo, d *schema.ResourceData, _ settingValues) error {
			run, tokens, secrets, approve := d.Get(runForks) == true, d.Get(sendTokens) == true, d.Get(sendSecrets) == true, d.Get(approveRuns) == true
			if !run && (tokens || secrets || approve) {
				return errors.New("disabled workflows cannot receive tokens or secrets or require approval")
			}
			opts := github.WorkflowsPermissionsOpt{
				RunWorkflowsFromForkPullRequests:  run,
				SendWriteTokensToWorkflows:        &tokens,
				SendSecretsAndVariables:           &secrets,
				RequireApprovalForForkPRWorkflows: &approve,
			}
			_, err := r.client.Repositories.UpdatePrivateRepoForkPRWorkflowSettings(ctx, r.owner, r.name, &opts)
			if err != nil {
				return fmt.Errorf("change private fork workflows: %w", err)
			}
			return nil
		},
	}
}
