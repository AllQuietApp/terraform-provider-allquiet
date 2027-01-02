package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &OrganizationScimGroupMapping{}
var _ resource.ResourceWithImportState = &OrganizationScimGroupMapping{}
var _ resource.ResourceWithValidateConfig = &OrganizationScimGroupMapping{}

func NewOrganizationScimGroupMapping() resource.Resource {
	return &OrganizationScimGroupMapping{}
}

type OrganizationScimGroupMapping struct {
	client *AllQuietAPIClient
}

func (r *OrganizationScimGroupMapping) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_scim_group_mapping"
}

func (r *OrganizationScimGroupMapping) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "How the SCIM groups of an organization map to teams and roles. The resource holds the whole mapping: what it leaves out is removed.\n\n" + setupKeyNote + "\n\n" +
			"**An apply takes effect at once.** Saving the mapping adds and removes team and organization memberships of every SCIM user, which also removes users from rotations and changes the billed seats. Read the plan before you apply it. SCIM changes only memberships that it created itself; a membership that a person created by hand is left as it is. `last_changes` holds the counts of the last apply.\n\n" +
			"Set either `automatic` or `group_mappings`. With neither, no group is mapped.\n\n" +
			"SCIM must be switched on first (`allquiet_organization_scim`). Take `organization_id` from that resource, so that Terraform creates them in this order. Teams that the mapping refers to can be created in the same apply.\n\n" +
			"**An existing mapping is never replaced by a create.** When the organization already has a mapping that differs from the configuration, creating this resource fails and changes nothing: import the mapping first (`terraform import`, with the id of the organization), so that a plan lists every difference. An empty stored mapping, or one that equals the configuration, is no obstacle. A SCIM group exists only after the identity provider pushed it, so a mapping can name only groups that `allquiet_organization_scim_groups` lists.\n\n" +
			"**A save that fails half-way.** All Quiet stores the mapping and then applies it to the memberships. When an apply fails with an error that is no refusal, such as a timeout or a server error, the mapping may be stored and only partly applied. A plain second apply then shows no change, because the state is read from All Quiet. Send the mapping again with `terraform apply -replace=<address of this resource>`: that saves the same mapping once more, which finishes it and removes nothing.\n\n" +
			"**Destroy.** Destroying the resource removes it from the state and leaves the mapping and the memberships in All Quiet, with a warning. To remove the memberships, apply an empty mapping first. While the mapping is stored, a later create with a different mapping is refused until the mapping is imported; that also holds for `terraform apply -replace` with a changed configuration.\n\n" +
			"Import the resource with the id of the organization.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id of the organization",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Id of the organization. Declare this resource once per organization.",
				Validators:          []validator.String{GuidValidator("Not a valid GUID")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"automatic": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Automatic mapping: All Quiet creates a team for every SCIM group and makes the members of the group members of that team. Cannot be combined with `group_mappings`.",
				Attributes: map[string]schema.Attribute{
					"filter": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Only groups whose display name contains this text are mapped, without regard to case. Without it every group is mapped.",
						Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"default_team_role": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "The role in the team of a group. Possible values are: " + fmt.Sprintf("%v", ValidTeamMembershipRoles),
						Validators:          []validator.String{stringvalidator.OneOf(ValidTeamMembershipRoles...)},
					},
					"default_organization_role": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "The role in the organization. Possible values are: " + fmt.Sprintf("%v", ValidOrganizationMembershipRoles),
						Validators:          []validator.String{stringvalidator.OneOf(ValidOrganizationMembershipRoles...)},
					},
				},
			},
			"group_mappings": schema.SetNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Manual mapping: one entry per SCIM group. Cannot be combined with `automatic`.",
				Validators:          []validator.Set{setvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"group_id": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Id of the SCIM group, from `allquiet_organization_scim_groups`. A group can appear once.",
							Validators:          []validator.String{GuidValidator("Not a valid GUID")},
						},
						"team_ids": schema.SetAttribute{
							Optional:            true,
							ElementType:         types.StringType,
							MarkdownDescription: "The teams of the organization whose members the members of the group become. Needs `team_role`.",
							Validators: []validator.Set{
								setvalidator.SizeAtLeast(1),
								setvalidator.ValueStringsAre(GuidValidator("Not a valid GUID")),
							},
						},
						"team_role": schema.StringAttribute{
							Optional:            true,
							MarkdownDescription: "The role in those teams. Required with `team_ids` and not allowed without. Possible values are: " + fmt.Sprintf("%v", ValidTeamMembershipRoles),
							Validators:          []validator.String{stringvalidator.OneOf(ValidTeamMembershipRoles...)},
						},
						"organization_role": schema.StringAttribute{
							Optional:            true,
							MarkdownDescription: "The role in the organization. Possible values are: " + fmt.Sprintf("%v", ValidOrganizationMembershipRoles),
							Validators:          []validator.String{stringvalidator.OneOf(ValidOrganizationMembershipRoles...)},
						},
					},
				},
			},
			"last_changes": schema.SingleNestedAttribute{
				Computed:            true,
				MarkdownDescription: "What the last apply of this resource changed. All Quiet reports it only in the answer to a save, so it is null after an import and does not follow changes that a SCIM push makes later.",
				Attributes: map[string]schema.Attribute{
					"team_memberships_added":                schema.Int64Attribute{Computed: true, MarkdownDescription: "Team memberships that were created"},
					"team_memberships_removed":              schema.Int64Attribute{Computed: true, MarkdownDescription: "Team memberships that were removed"},
					"organization_memberships_added":        schema.Int64Attribute{Computed: true, MarkdownDescription: "Organization memberships that were created"},
					"organization_memberships_removed":      schema.Int64Attribute{Computed: true, MarkdownDescription: "Organization memberships that were removed"},
					"team_membership_roles_changed":         schema.Int64Attribute{Computed: true, MarkdownDescription: "Team memberships whose role changed"},
					"organization_membership_roles_changed": schema.Int64Attribute{Computed: true, MarkdownDescription: "Organization memberships whose role changed"},
					"teams_created":                         schema.Int64Attribute{Computed: true, MarkdownDescription: "Teams that automatic mapping created"},
				},
			},
		},
	}
}

func (r *OrganizationScimGroupMapping) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*AllQuietAPIClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *AllQuietAPIClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *OrganizationScimGroupMapping) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config OrganizationScimGroupMappingModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(scimGroupMappingProblems(ctx, config)...)
}

func (r *OrganizationScimGroupMapping) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OrganizationScimGroupMappingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.create(ctx, &plan, &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *OrganizationScimGroupMapping) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan OrganizationScimGroupMappingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

const scimGroupMappingExistsSummary = "All Quiet already holds a SCIM group mapping for this organization"

const scimGroupMappingExistsDetail = "The organization has a SCIM group mapping that differs from this configuration. Creating the resource would replace it, and memberships would be removed that no plan listed, because the plan of a new resource shows only what it adds. Nothing was changed.\n\n" +
	"Import the mapping first with `terraform import <address of this resource> <organization id>`, or with an `import` block. The next plan then shows every difference between the stored mapping and this configuration."

const scimGroupMappingMayBeStoredDetail = "\n\nThe request failed without an answer that refuses it, so the mapping may be stored and only partly applied to the memberships. All Quiet finishes it when the same mapping is saved again. A plain second apply will show no change when the mapping is stored, because the state is read from All Quiet. Send it again with `terraform apply -replace=<address of this resource>`; that saves the same mapping once more and removes nothing."

func (r *OrganizationScimGroupMapping) create(ctx context.Context, plan *OrganizationScimGroupMappingModel, diagnostics *diag.Diagnostics) bool {
	stored, err := r.client.ReadScimGroupMapping(ctx, plan.OrganizationId.ValueString())
	if err != nil {
		addSetupError(diagnostics, "The SCIM group mapping could not be read", err)
		return false
	}
	isInTheWay, problems := storedScimGroupMappingIsInTheWay(ctx, stored, *plan)
	diagnostics.Append(problems...)
	if diagnostics.HasError() {
		return false
	}
	if isInTheWay {
		diagnostics.AddError(scimGroupMappingExistsSummary, scimGroupMappingExistsDetail)
		return false
	}
	return r.save(ctx, plan, diagnostics)
}

// The state keeps the mapping of the plan and takes the counts from the answer.
func (r *OrganizationScimGroupMapping) save(ctx context.Context, plan *OrganizationScimGroupMappingModel, diagnostics *diag.Diagnostics) bool {
	body, problems := scimGroupMappingRequestOf(ctx, *plan)
	diagnostics.Append(problems...)
	if diagnostics.HasError() {
		return false
	}
	saved, err := r.client.SaveScimGroupMapping(ctx, plan.OrganizationId.ValueString(), body)
	if errors.Is(err, errScimGroupMappingMayBeStored) {
		diagnostics.AddError("The SCIM group mapping was not saved", setupErrorDetail(err)+scimGroupMappingMayBeStoredDetail)
		return false
	}
	if err != nil {
		addSetupError(diagnostics, "The SCIM group mapping was not saved", err)
		return false
	}
	plan.Id = plan.OrganizationId
	plan.LastChanges = scimGroupMappingChangesObject(saved.Changes)
	return true
}

func (r *OrganizationScimGroupMapping) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OrganizationScimGroupMappingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mapping, err := r.client.ReadScimGroupMapping(ctx, state.OrganizationId.ValueString())
	if err != nil {
		addSetupError(&resp.Diagnostics, "The SCIM group mapping could not be read", err)
		return
	}
	state.Id = state.OrganizationId
	state.Automatic, state.GroupMappings = scimGroupMappingStateOf(mapping)
	if state.LastChanges.IsUnknown() {
		state.LastChanges = types.ObjectNull(scimGroupMappingChangesAttributes)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *OrganizationScimGroupMapping) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning(
		"The SCIM group mapping stays in All Quiet",
		"The resource left the state. The mapping and the memberships it gave stay as they are, and SCIM goes on applying the mapping. To remove the memberships, apply an empty mapping before you destroy the resource. While the mapping is stored, a later create with a different mapping is refused until the mapping is imported; that also holds for `terraform apply -replace` with a changed configuration.",
	)
}

func (r *OrganizationScimGroupMapping) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), req.ID)...)
}
