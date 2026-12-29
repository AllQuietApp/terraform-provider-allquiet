package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func memberUserIdAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The user id of the user. Provide either `user_id` or `email`.",
		Optional:            true,
		Computed:            true,
	}
}

func memberEmailAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The email address of the user. Provide either `user_id` or `email`. When the API key can read an account with this address, that account becomes the member. Otherwise All Quiet sends an invitation to the address, and `user_id` stays empty until it is accepted. Changing only `role` of an invitation that is not accepted yet changes the invitation in place, and All Quiet sends no new mail. Another address replaces the invitation and sends a new one. For a user that the same configuration manages, set `user_id`: an address that Terraform changes in the same run is not yet the address of the account when the membership is planned, and the membership would be replaced.",
		Optional:            true,
		Sensitive:           true,
		Validators:          []validator.String{stringvalidator.LengthBetween(3, 500)},
	}
}

func memberConfigValidators() []resource.ConfigValidator {
	return []resource.ConfigValidator{resourcevalidator.ExactlyOneOf(path.MatchRoot("user_id"), path.MatchRoot("email"))}
}

// planMember decides what happens to user_id when the member is given by email. All Quiet updates a membership
// whose user is known, and the role of an invitation that keeps its address. Everything else replaces the membership.
func planMember(ctx context.Context, client *AllQuietAPIClient, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || req.Plan.Raw.Equal(req.State.Raw) {
		return
	}

	var plannedEmail, storedEmail, storedUserId types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("email"), &plannedEmail)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("email"), &storedEmail)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("user_id"), &storedUserId)...)
	if resp.Diagnostics.HasError() || plannedEmail.IsNull() {
		return
	}

	sameMember, err := isSameMember(plannedEmail, storedEmail, storedUserId, func(userId string, email string) (bool, error) {
		return client.userHasEmail(ctx, userId, email)
	})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to check whether the member of this membership has the configured email address, got error: %s", err))
		return
	}
	if !sameMember {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("user_id"), types.StringUnknown())...)
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("user_id"))
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("user_id"), storedUserId)...)
}

// isSameMember tells whether the planned address belongs to the user of the membership. The address in the state
// is the one of the configuration, so it is out of date once the user has a new address in All Quiet. A different
// address is therefore looked up before a replacement is planned, which would end the membership of that user.
func isSameMember(plannedEmail, storedEmail, storedUserId types.String, userHasEmail func(userId string, email string) (bool, error)) (bool, error) {
	if plannedEmail.IsUnknown() {
		return false, nil
	}
	if storedUserId.IsNull() {
		// An invitation that is not accepted yet has no user. It stays the same member while its address stays.
		return !storedEmail.IsNull() && strings.EqualFold(plannedEmail.ValueString(), storedEmail.ValueString()), nil
	}
	if strings.EqualFold(plannedEmail.ValueString(), storedEmail.ValueString()) {
		return true, nil
	}
	return userHasEmail(storedUserId.ValueString(), plannedEmail.ValueString())
}

func (c *AllQuietAPIClient) userHasEmail(ctx context.Context, userId string, email string) (bool, error) {
	if c == nil {
		return false, errors.New("the provider is not configured")
	}
	user, err := getJSON[userDataSourceResponse](ctx, c, "/user/"+url.PathEscape(userId))
	if err != nil {
		return false, err
	}
	return strings.EqualFold(user.Email, email), nil
}

// createMember returns what a create request sends: the user or the address, never both.
func createMember(userId, email types.String) (*string, *string) {
	if !email.IsNull() {
		return nil, email.ValueStringPointer()
	}
	return userId.ValueStringPointer(), nil
}

// updateMember returns what an update request sends: the user when All Quiet knows one, otherwise the address of
// the invitation, which All Quiet then leaves as it is and sends no mail for.
func updateMember(userId, email types.String) (*string, *string) {
	if !userId.IsNull() && !userId.IsUnknown() {
		return userId.ValueStringPointer(), nil
	}
	return nil, knownStringPointer(email)
}

// planInvitationOfAnotherTeam replaces an invitation by address whose team changes, because All Quiet refuses to
// move it: "An invitation that is addressed by email cannot be moved to another team."
func planInvitationOfAnotherTeam(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plannedEmail, storedUserId, plannedTeamId, storedTeamId types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("email"), &plannedEmail)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("user_id"), &storedUserId)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("team_id"), &plannedTeamId)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("team_id"), &storedTeamId)...)
	if resp.Diagnostics.HasError() || plannedEmail.IsNull() || !storedUserId.IsNull() || plannedTeamId.Equal(storedTeamId) {
		return
	}
	for _, replaced := range resp.RequiresReplace {
		if replaced.Equal(path.Root("user_id")) {
			return
		}
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("user_id"), types.StringUnknown())...)
	resp.RequiresReplace = append(resp.RequiresReplace, path.Root("team_id"))
}

// readMemberEmail keeps the address of the configuration, because All Quiet does not return it for an account.
func readMemberEmail(stored types.String, userId *string, email *string) types.String {
	if email == nil || strings.EqualFold(stored.ValueString(), *email) || (stored.IsNull() && userId != nil) {
		return stored
	}
	return types.StringValue(*email)
}
