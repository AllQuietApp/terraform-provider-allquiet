package provider

import (
	"context"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

type OrganizationScimGroupMappingModel struct {
	Id             types.String `tfsdk:"id"`
	OrganizationId types.String `tfsdk:"organization_id"`
	Automatic      types.Object `tfsdk:"automatic"`
	GroupMappings  types.Set    `tfsdk:"group_mappings"`
	LastChanges    types.Object `tfsdk:"last_changes"`
}

type scimAutomaticMappingModel struct {
	Filter                  types.String `tfsdk:"filter"`
	DefaultTeamRole         types.String `tfsdk:"default_team_role"`
	DefaultOrganizationRole types.String `tfsdk:"default_organization_role"`
}

type scimGroupMappingEntryModel struct {
	GroupId          types.String `tfsdk:"group_id"`
	TeamIds          types.Set    `tfsdk:"team_ids"`
	TeamRole         types.String `tfsdk:"team_role"`
	OrganizationRole types.String `tfsdk:"organization_role"`
}

var scimAutomaticMappingAttributes = map[string]attr.Type{
	"filter":                    types.StringType,
	"default_team_role":         types.StringType,
	"default_organization_role": types.StringType,
}

var scimGroupMappingEntryAttributes = map[string]attr.Type{
	"group_id":          types.StringType,
	"team_ids":          types.SetType{ElemType: types.StringType},
	"team_role":         types.StringType,
	"organization_role": types.StringType,
}

var scimGroupMappingChangesAttributes = map[string]attr.Type{
	"team_memberships_added":                types.Int64Type,
	"team_memberships_removed":              types.Int64Type,
	"organization_memberships_added":        types.Int64Type,
	"organization_memberships_removed":      types.Int64Type,
	"team_membership_roles_changed":         types.Int64Type,
	"organization_membership_roles_changed": types.Int64Type,
	"teams_created":                         types.Int64Type,
}

// The rules All Quiet applies to the shape of a mapping, with its messages. What depends on the organization, such
// as whether a group or a team belongs to it, is left to All Quiet.
func scimGroupMappingProblems(ctx context.Context, model OrganizationScimGroupMappingModel) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if model.GroupMappings.IsUnknown() || model.Automatic.IsUnknown() {
		return diagnostics
	}
	entries := []scimGroupMappingEntryModel{}
	if !model.GroupMappings.IsNull() {
		diagnostics.Append(model.GroupMappings.ElementsAs(ctx, &entries, false)...)
	}
	if diagnostics.HasError() {
		return diagnostics
	}

	groupMappings := path.Root("group_mappings")
	if !model.Automatic.IsNull() && len(entries) > 0 {
		diagnostics.AddAttributeError(groupMappings, "Automatic and manual mapping together",
			"Automatic mapping cannot be combined with group mappings. Set either automatic or group_mappings.")
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if !entry.GroupId.IsUnknown() {
			groupId := strings.ToLower(entry.GroupId.ValueString())
			if seen[groupId] {
				diagnostics.AddAttributeError(groupMappings, "A SCIM group is mapped twice", "A SCIM group can appear only once in the group mappings.")
			}
			seen[groupId] = true
		}
		if entry.TeamIds.IsUnknown() || entry.TeamRole.IsUnknown() {
			continue
		}
		hasTeams := len(entry.TeamIds.Elements()) > 0
		hasTeamRole := !entry.TeamRole.IsNull()
		if hasTeams && !hasTeamRole {
			diagnostics.AddAttributeError(groupMappings, "A team role is missing", "Team role is required for a group that maps to teams.")
		}
		if !hasTeams && hasTeamRole {
			diagnostics.AddAttributeError(groupMappings, "A team role without teams", "A group that maps to no team cannot have a team role.")
		}
	}
	return diagnostics
}

func scimGroupMappingRequestOf(ctx context.Context, model OrganizationScimGroupMappingModel) (*scimGroupMappingBody, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	body := &scimGroupMappingBody{GroupMappings: []scimGroupMappingEntry{}}

	if !model.Automatic.IsNull() {
		var automatic scimAutomaticMappingModel
		diagnostics.Append(model.Automatic.As(ctx, &automatic, basetypes.ObjectAsOptions{})...)
		body.AutoMappingEnabled = true
		body.AutoMappingFilter = knownStringPointer(automatic.Filter)
		body.DefaultTeamRole = knownStringPointer(automatic.DefaultTeamRole)
		body.DefaultOrganizationRole = knownStringPointer(automatic.DefaultOrganizationRole)
	}

	entries := []scimGroupMappingEntryModel{}
	if !model.GroupMappings.IsNull() {
		diagnostics.Append(model.GroupMappings.ElementsAs(ctx, &entries, false)...)
	}
	for _, entry := range entries {
		teamIds := []string{}
		if !entry.TeamIds.IsNull() {
			diagnostics.Append(entry.TeamIds.ElementsAs(ctx, &teamIds, false)...)
		}
		sort.Strings(teamIds)
		body.GroupMappings = append(body.GroupMappings, scimGroupMappingEntry{
			GroupId:          entry.GroupId.ValueString(),
			TeamIds:          teamIds,
			TeamRole:         knownStringPointer(entry.TeamRole),
			OrganizationRole: knownStringPointer(entry.OrganizationRole),
		})
	}
	sort.Slice(body.GroupMappings, func(i, j int) bool { return body.GroupMappings[i].GroupId < body.GroupMappings[j].GroupId })
	return body, diagnostics
}

// An empty text, an empty list of teams and an empty mapping are null in the state, as in a configuration that
// leaves them out.
func scimGroupMappingStateOf(response *scimGroupMappingResponse) (types.Object, types.Set) {
	automatic := types.ObjectNull(scimAutomaticMappingAttributes)
	if response.AutoMappingEnabled {
		automatic = types.ObjectValueMust(scimAutomaticMappingAttributes, map[string]attr.Value{
			"filter":                    textOrNull(response.AutoMappingFilter),
			"default_team_role":         textOrNull(response.DefaultTeamRole),
			"default_organization_role": textOrNull(response.DefaultOrganizationRole),
		})
	}

	entryType := types.ObjectType{AttrTypes: scimGroupMappingEntryAttributes}
	if len(response.GroupMappings) == 0 {
		return automatic, types.SetNull(entryType)
	}
	entries := make([]attr.Value, 0, len(response.GroupMappings))
	for _, entry := range response.GroupMappings {
		teamIds := types.SetNull(types.StringType)
		if len(entry.TeamIds) > 0 {
			elements := make([]attr.Value, 0, len(entry.TeamIds))
			for _, teamId := range entry.TeamIds {
				elements = append(elements, types.StringValue(teamId))
			}
			teamIds = types.SetValueMust(types.StringType, elements)
		}
		entries = append(entries, types.ObjectValueMust(scimGroupMappingEntryAttributes, map[string]attr.Value{
			"group_id":          types.StringValue(entry.GroupId),
			"team_ids":          teamIds,
			"team_role":         textOrNull(entry.TeamRole),
			"organization_role": textOrNull(entry.OrganizationRole),
		}))
	}
	return automatic, types.SetValueMust(entryType, entries)
}

func scimGroupMappingChangesObject(changes *scimGroupMappingChanges) types.Object {
	if changes == nil {
		return types.ObjectNull(scimGroupMappingChangesAttributes)
	}
	return types.ObjectValueMust(scimGroupMappingChangesAttributes, map[string]attr.Value{
		"team_memberships_added":                types.Int64Value(changes.TeamMembershipsAdded),
		"team_memberships_removed":              types.Int64Value(changes.TeamMembershipsRemoved),
		"organization_memberships_added":        types.Int64Value(changes.OrganizationMembershipsAdded),
		"organization_memberships_removed":      types.Int64Value(changes.OrganizationMembershipsRemoved),
		"team_membership_roles_changed":         types.Int64Value(changes.TeamMembershipRolesChanged),
		"organization_membership_roles_changed": types.Int64Value(changes.OrganizationMembershipRolesChanged),
		"teams_created":                         types.Int64Value(changes.TeamsCreated),
	})
}

func textOrNull(text *string) types.String {
	if text == nil || *text == "" {
		return types.StringNull()
	}
	return types.StringValue(*text)
}

func scimGroupsNamed(groups []scimGroupResponse, displayName types.String) []scimGroupResponse {
	if displayName.IsNull() || displayName.IsUnknown() {
		return groups
	}
	selected := []scimGroupResponse{}
	for _, group := range groups {
		if group.DisplayName != nil && *group.DisplayName == displayName.ValueString() {
			selected = append(selected, group)
		}
	}
	return selected
}

// A create must not replace a mapping that All Quiet already holds: the plan of a create lists only what it adds,
// so memberships would be removed that no plan showed.
func storedScimGroupMappingIsInTheWay(ctx context.Context, stored *scimGroupMappingResponse, plan OrganizationScimGroupMappingModel) (bool, diag.Diagnostics) {
	storedAutomatic, storedGroups := scimGroupMappingStateOf(withLowerCaseIds(stored.AutoMappingEnabled, stored.AutoMappingFilter, stored.DefaultTeamRole, stored.DefaultOrganizationRole, stored.GroupMappings))
	if storedAutomatic.IsNull() && storedGroups.IsNull() {
		return false, nil
	}
	body, diagnostics := scimGroupMappingRequestOf(ctx, plan)
	if diagnostics.HasError() {
		return false, diagnostics
	}
	plannedAutomatic, plannedGroups := scimGroupMappingStateOf(withLowerCaseIds(body.AutoMappingEnabled, body.AutoMappingFilter, body.DefaultTeamRole, body.DefaultOrganizationRole, body.GroupMappings))
	return !storedAutomatic.Equal(plannedAutomatic) || !storedGroups.Equal(plannedGroups), diagnostics
}

func withLowerCaseIds(automatic bool, filter, teamRole, organizationRole *string, groups []scimGroupMappingEntry) *scimGroupMappingResponse {
	mapping := &scimGroupMappingResponse{AutoMappingEnabled: automatic, AutoMappingFilter: filter, DefaultTeamRole: teamRole, DefaultOrganizationRole: organizationRole}
	for _, group := range groups {
		teamIds := make([]string, 0, len(group.TeamIds))
		for _, teamId := range group.TeamIds {
			teamIds = append(teamIds, strings.ToLower(teamId))
		}
		mapping.GroupMappings = append(mapping.GroupMappings, scimGroupMappingEntry{
			GroupId: strings.ToLower(group.GroupId), TeamIds: teamIds, TeamRole: group.TeamRole, OrganizationRole: group.OrganizationRole,
		})
	}
	return mapping
}
