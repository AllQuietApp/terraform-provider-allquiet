package provider

import (
	"context"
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
		MarkdownDescription: "The email address of the user. Provide either `user_id` or `email`. When the API key can read an account with this address, that account becomes the member. Otherwise All Quiet sends an invitation to the address, and `user_id` stays empty until it is accepted. A change to an invitation that is not accepted yet replaces it and sends a new one.",
		Optional:            true,
		Sensitive:           true,
		Validators:          []validator.String{stringvalidator.LengthBetween(3, 500)},
	}
}

func memberConfigValidators() []resource.ConfigValidator {
	return []resource.ConfigValidator{resourcevalidator.ExactlyOneOf(path.MatchRoot("user_id"), path.MatchRoot("email"))}
}

// planMember decides what happens to user_id when the member is given by email. All Quiet only updates
// a membership whose user is known, so everything else replaces the membership.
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

	sameMember := !plannedEmail.IsUnknown() && !storedUserId.IsNull()
	if sameMember && !strings.EqualFold(plannedEmail.ValueString(), storedEmail.ValueString()) {
		sameMember = storedEmail.IsNull() && client.userHasEmail(ctx, storedUserId.ValueString(), plannedEmail.ValueString())
	}
	if !sameMember {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("user_id"), types.StringUnknown())...)
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("user_id"))
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("user_id"), storedUserId)...)
}

func (c *AllQuietAPIClient) userHasEmail(ctx context.Context, userId string, email string) bool {
	if c == nil {
		return false
	}
	user, err := getJSON[userDataSourceResponse](ctx, c, "/user/"+url.PathEscape(userId))
	return err == nil && strings.EqualFold(user.Email, email)
}

// createMember returns what a create request sends: the user or the address, never both.
func createMember(userId, email types.String) (*string, *string) {
	if !email.IsNull() {
		return nil, email.ValueStringPointer()
	}
	return userId.ValueStringPointer(), nil
}

// readMemberEmail keeps the address of the configuration, because All Quiet does not return it for an account.
func readMemberEmail(stored types.String, userId *string, email *string) types.String {
	if email == nil || strings.EqualFold(stored.ValueString(), *email) || (stored.IsNull() && userId != nil) {
		return stored
	}
	return types.StringValue(*email)
}
