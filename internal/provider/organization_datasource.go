package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

func NewOrganizationDataSource() datasource.DataSource {
	return &lookupDataSource[OrganizationModel]{
		name:       "organization",
		validators: exactlyOneOf("id", "display_name"),
		schema: schema.Schema{
			MarkdownDescription: "An organization that the API key covers",
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{
					MarkdownDescription: "Id of the organization to look up",
					Optional:            true,
					Computed:            true,
				},
				"display_name": schema.StringAttribute{
					MarkdownDescription: "Display name of the organization to look up. Fails when several organizations have this name.",
					Optional:            true,
					Computed:            true,
				},
				"root_organization_id": schema.StringAttribute{
					MarkdownDescription: "The organization that this one belongs to. Empty for a root organization.",
					Computed:            true,
				},
				"is_root_organization": schema.BoolAttribute{
					MarkdownDescription: organizationIsRootDescription,
					Computed:            true,
				},
				"root_organization_display_name": readOnlyString(organizationRootDisplayNameDescription),
				"billable_user_id":               readOnlyString(organizationBillableUserDescription),
				"created_at":                     readOnlyString(organizationCreatedAtDescription),
				"updated_at":                     readOnlyString(organizationUpdatedAtDescription),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *OrganizationModel) error {
			var organization *organizationResponse
			var err error
			if data.Id.IsNull() {
				organization, err = client.FindOrganizationByDisplayName(ctx, data.DisplayName.ValueString())
			} else {
				organization, err = client.GetOrganization(ctx, data.Id.ValueString())
			}
			if err != nil {
				return err
			}
			mapOrganizationResponseToModel(organization, data)
			return nil
		},
	}
}
