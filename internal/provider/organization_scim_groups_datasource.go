package provider

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type OrganizationScimGroupsDataSourceModel struct {
	OrganizationId types.String                 `tfsdk:"organization_id"`
	DisplayName    types.String                 `tfsdk:"display_name"`
	Groups         []OrganizationScimGroupModel `tfsdk:"groups"`
}

type OrganizationScimGroupModel struct {
	Id          types.String `tfsdk:"id"`
	DisplayName types.String `tfsdk:"display_name"`
	ExternalId  types.String `tfsdk:"external_id"`
}

func NewOrganizationScimGroupsDataSource() datasource.DataSource {
	return &lookupDataSource[OrganizationScimGroupsDataSourceModel]{
		name: "organization_scim_groups",
		schema: schema.Schema{
			MarkdownDescription: "The groups that the identity provider pushed to an organization through SCIM, for `group_mappings` of `allquiet_organization_scim_group_mapping`. The members of a group are not listed.\n\n" + setupKeyNote,
			Attributes: map[string]schema.Attribute{
				"organization_id": schema.StringAttribute{
					MarkdownDescription: "ID of the organization whose SCIM groups are listed",
					Required:            true,
					Validators:          []validator.String{GuidValidator("Not a valid GUID")},
				},
				"display_name": schema.StringAttribute{
					MarkdownDescription: "Lists only the groups with exactly this display name. An identity provider can push several groups with the same name, so check that `groups` holds one entry before you use the first. Left out, every group is listed.",
					Optional:            true,
				},
				"groups": readOnlyList("List of SCIM groups", map[string]schema.Attribute{
					"id":           readOnlyString("Id of the SCIM group in All Quiet"),
					"display_name": readOnlyString("Display name of the group at the identity provider"),
					"external_id":  readOnlyString("Id of the group at the identity provider"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *OrganizationScimGroupsDataSourceModel) error {
			groups, err := client.ListScimGroups(ctx, data.OrganizationId.ValueString())
			if err != nil {
				return errors.New(setupErrorDetail(err))
			}
			groups = scimGroupsNamed(groups, data.DisplayName)
			data.Groups = make([]OrganizationScimGroupModel, len(groups))
			for i, group := range groups {
				data.Groups[i] = OrganizationScimGroupModel{
					Id:          types.StringValue(group.Id),
					DisplayName: types.StringPointerValue(group.DisplayName),
					ExternalId:  types.StringPointerValue(group.ExternalId),
				}
			}
			return nil
		},
	}
}
