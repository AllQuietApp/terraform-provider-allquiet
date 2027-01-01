# The API key of the provider must be a key of the organization itself: not restricted to teams and,
# when it has scopes, with the scope for single sign-on and SCIM setup.
locals {
  organization_id = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
}

resource "allquiet_team" "platform" {
  display_name = "Platform"
}

resource "allquiet_organization_scim" "example" {
  organization_id = local.organization_id
}

data "allquiet_organization_scim_groups" "engineering" {
  organization_id = local.organization_id
  display_name    = "Engineering"
}

# Applying the mapping changes memberships at once: read the plan first.
resource "allquiet_organization_scim_group_mapping" "example" {
  organization_id = allquiet_organization_scim.example.organization_id

  group_mappings = [
    {
      group_id          = data.allquiet_organization_scim_groups.engineering.groups[0].id
      team_ids          = [allquiet_team.platform.id]
      team_role         = "Member"
      organization_role = "Member"
    },
  ]
}

# Alternatively, let All Quiet create a team for every SCIM group whose name contains "Team":
#
#   automatic = {
#     filter            = "Team"
#     default_team_role = "Member"
#   }

output "membership_changes_of_the_last_apply" {
  value = allquiet_organization_scim_group_mapping.example.last_changes
}
