package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type OrganizationUsersDataSourceModel struct {
	OrganizationId types.String            `tfsdk:"organization_id"`
	Search         types.String            `tfsdk:"search"`
	Users          []OrganizationUserModel `tfsdk:"users"`
}

type OrganizationUserModel struct {
	Id                 types.String `tfsdk:"id"`
	Email              types.String `tfsdk:"email"`
	DisplayName        types.String `tfsdk:"display_name"`
	TimeZoneId         types.String `tfsdk:"time_zone_id"`
	EmailConfirmed     types.Bool   `tfsdk:"email_confirmed"`
	IsProvisioned      types.Bool   `tfsdk:"is_provisioned"`
	ProvisioningSource types.String `tfsdk:"provisioning_source"`
	Association        types.String `tfsdk:"association"`
}

type organizationUserResponse struct {
	Id                 string  `json:"id"`
	Email              *string `json:"email"`
	DisplayName        *string `json:"displayName"`
	TimeZoneId         *string `json:"timeZoneId"`
	EmailConfirmed     bool    `json:"emailConfirmed"`
	IsProvisioned      bool    `json:"isProvisioned"`
	ProvisioningSource *string `json:"provisioningSource"`
	Association        string  `json:"association"`
}

func NewOrganizationUsersDataSource() datasource.DataSource {
	return &lookupDataSource[OrganizationUsersDataSourceModel]{
		name: "organization_users",
		schema: schema.Schema{
			MarkdownDescription: "The users of an organization: the users that the organization provisioned (with Terraform, the Public API or SCIM) and the users who are connected to it by an organization membership or by a membership in one of its teams, sorted by display name and email. " +
				"Unlike `allquiet_users`, it also lists users who are connected by a membership only. An invitation that was sent to an address and not accepted yet is not listed.\n\n" +
				"The API key must cover the whole organization and may list users; a key that is limited to teams is refused.",
			Attributes: map[string]schema.Attribute{
				"organization_id": schema.StringAttribute{
					MarkdownDescription: "ID of the organization whose users are listed",
					Required:            true,
				},
				"search": schema.StringAttribute{
					MarkdownDescription: "Text that the display name or the email must contain, in any upper and lower case. Left out, every user of the organization is listed.",
					Optional:            true,
				},
				"users": readOnlyList("List of users", map[string]schema.Attribute{
					"id":           readOnlyString("User ID"),
					"email":        schema.StringAttribute{MarkdownDescription: "Email address of the user", Computed: true, Sensitive: true},
					"display_name": schema.StringAttribute{MarkdownDescription: "Display name of the user", Computed: true, Sensitive: true},
					"time_zone_id": readOnlyString("The timezone id of the user"),
					"email_confirmed": schema.BoolAttribute{
						MarkdownDescription: "Whether the user has confirmed the email address",
						Computed:            true,
					},
					"is_provisioned": schema.BoolAttribute{
						MarkdownDescription: "Whether an organization provisioned the user (with Terraform, the Public API or SCIM), as opposed to a user who signed up",
						Computed:            true,
					},
					"provisioning_source": readOnlyString("What provisioned the user, for example `Terraform`. Not set for a user who signed up."),
					"association":         readOnlyString("How the user belongs to the organization: `provisioned` when this organization provisioned the user, `member` when the user is connected by a membership only"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *OrganizationUsersDataSourceModel) error {
			users, err := listAll[organizationUserResponse](ctx, client,
				addOptionalQueryParams(organizationPath(data.OrganizationId.ValueString())+"/users", map[string]types.String{"search": data.Search}), "users")
			if err != nil {
				return err
			}
			data.Users = make([]OrganizationUserModel, len(users))
			for i, user := range users {
				data.Users[i] = OrganizationUserModel{
					Id:                 types.StringValue(user.Id),
					Email:              types.StringPointerValue(user.Email),
					DisplayName:        types.StringPointerValue(user.DisplayName),
					TimeZoneId:         types.StringPointerValue(user.TimeZoneId),
					EmailConfirmed:     types.BoolValue(user.EmailConfirmed),
					IsProvisioned:      types.BoolValue(user.IsProvisioned),
					ProvisioningSource: types.StringPointerValue(user.ProvisioningSource),
					Association:        types.StringValue(user.Association),
				}
			}
			return nil
		},
	}
}
