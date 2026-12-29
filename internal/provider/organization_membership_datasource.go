package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type OrganizationMembershipDataSourceModel struct {
	Id             types.String `tfsdk:"id"`
	OrganizationId types.String `tfsdk:"organization_id"`
	UserId         types.String `tfsdk:"user_id"`
	Email          types.String `tfsdk:"email"`
	Role           types.String `tfsdk:"role"`
	ActivatedAt    types.String `tfsdk:"activated_at"`
}

type OrganizationMembershipsDataSourceModel struct {
	OrganizationId          types.String                            `tfsdk:"organization_id"`
	UserId                  types.String                            `tfsdk:"user_id"`
	Role                    types.String                            `tfsdk:"role"`
	OrganizationMemberships []OrganizationMembershipDataSourceModel `tfsdk:"organization_memberships"`
}

const (
	organizationMembershipEmailDescription       = "The address the membership was invited by. Empty for a membership that was created with a user."
	organizationMembershipActivatedAtDescription = "Date and time in UTC at which the user accepted the membership. Empty while the invitation is not accepted."
)

func NewOrganizationMembershipDataSource() datasource.DataSource {
	return &lookupDataSource[OrganizationMembershipDataSourceModel]{
		name: "organization_membership",
		schema: schema.Schema{
			MarkdownDescription: "The membership of a user in an organization. Invitations that were sent to an email address and not accepted yet are not found.",
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{
					MarkdownDescription: "Organization membership ID",
					Computed:            true,
				},
				"user_id": schema.StringAttribute{
					MarkdownDescription: "ID of the user to look up",
					Required:            true,
				},
				"organization_id": schema.StringAttribute{
					MarkdownDescription: "ID of the organization to look in. Defaults to `organization_id` of the provider, or to the only organization of the API key.",
					Optional:            true,
					Computed:            true,
				},
				"role": schema.StringAttribute{
					MarkdownDescription: "Role of the user in the organization",
					Computed:            true,
				},
				"email":        schema.StringAttribute{MarkdownDescription: organizationMembershipEmailDescription, Computed: true, Sensitive: true},
				"activated_at": schema.StringAttribute{MarkdownDescription: organizationMembershipActivatedAtDescription, Computed: true},
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *OrganizationMembershipDataSourceModel) error {
			membership, err := findOne(ctx, client,
				organizationMembershipListPath(data.OrganizationId, data.UserId, types.StringNull()), "organizationMemberships",
				fmt.Sprintf("organization membership of the user %s", data.UserId.ValueString()),
				func(organizationMembershipResponse) bool { return true })
			if err != nil {
				return err
			}
			*data = mapOrganizationMembershipToDataSourceModel(membership)
			return nil
		},
	}
}

func NewOrganizationMembershipsDataSource() datasource.DataSource {
	return &lookupDataSource[OrganizationMembershipsDataSourceModel]{
		name: "organization_memberships",
		schema: schema.Schema{
			MarkdownDescription: "The memberships of an organization. An invitation that was sent to an email address and is not accepted yet is listed with `email` and without `user_id`.",
			Attributes: map[string]schema.Attribute{
				"organization_id": schema.StringAttribute{
					MarkdownDescription: "ID of the organization to filter by. Defaults to `organization_id` of the provider, or to every organization of the API key.",
					Optional:            true,
				},
				"user_id": schema.StringAttribute{
					MarkdownDescription: "ID of the user to filter by",
					Optional:            true,
				},
				"role": schema.StringAttribute{
					MarkdownDescription: "Role to filter by. Possible values are: " + strings.Join(ValidOrganizationMembershipRoles, ", "),
					Optional:            true,
					Validators:          []validator.String{stringvalidator.OneOf(ValidOrganizationMembershipRoles...)},
				},
				"organization_memberships": schema.ListNestedAttribute{
					MarkdownDescription: "List of organization memberships",
					Computed:            true,
					NestedObject: schema.NestedAttributeObject{
						Attributes: map[string]schema.Attribute{
							"id":              schema.StringAttribute{MarkdownDescription: "Organization membership ID", Computed: true},
							"organization_id": schema.StringAttribute{MarkdownDescription: "Organization ID", Computed: true},
							"user_id":         schema.StringAttribute{MarkdownDescription: "User ID. Empty for an invitation that was sent to an email address and is not accepted yet.", Computed: true},
							"email":           schema.StringAttribute{MarkdownDescription: organizationMembershipEmailDescription, Computed: true, Sensitive: true},
							"role":            schema.StringAttribute{MarkdownDescription: "Role of the user in the organization", Computed: true},
							"activated_at":    schema.StringAttribute{MarkdownDescription: organizationMembershipActivatedAtDescription, Computed: true},
						},
					},
				},
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *OrganizationMembershipsDataSourceModel) error {
			memberships, err := listAll[organizationMembershipResponse](ctx, client,
				organizationMembershipListPath(data.OrganizationId, data.UserId, data.Role), "organizationMemberships")
			if err != nil {
				return err
			}
			data.OrganizationMemberships = make([]OrganizationMembershipDataSourceModel, len(memberships))
			for i := range memberships {
				data.OrganizationMemberships[i] = mapOrganizationMembershipToDataSourceModel(&memberships[i])
			}
			return nil
		},
	}
}

func organizationMembershipListPath(organizationId, userId, role types.String) string {
	return addOptionalQueryParams("/organization-membership/search/list", map[string]types.String{
		organizationIdQueryParameter: organizationId,
		"userId":                     userId,
		"role":                       role,
	})
}

func addOptionalQueryParams(path string, parameters map[string]types.String) string {
	for name, value := range parameters {
		if !value.IsNull() {
			path = AddQueryParam(path, name, value.ValueString())
		}
	}
	return path
}

type queryParameter struct {
	name  string
	value types.String
}

func addOptionalQueryParamsInOrder(path string, parameters ...queryParameter) string {
	for _, parameter := range parameters {
		if !parameter.value.IsNull() {
			path = AddQueryParam(path, parameter.name, parameter.value.ValueString())
		}
	}
	return path
}

func mapOrganizationMembershipToDataSourceModel(membership *organizationMembershipResponse) OrganizationMembershipDataSourceModel {
	return OrganizationMembershipDataSourceModel{
		Id:             types.StringValue(membership.Id),
		OrganizationId: types.StringValue(membership.OrganizationId),
		UserId:         types.StringPointerValue(membership.UserId),
		Email:          types.StringPointerValue(membership.Email),
		Role:           types.StringValue(membership.Role),
		ActivatedAt:    types.StringPointerValue(membership.ActivatedAt),
	}
}
