# The group mapping is set up with the personal access token of an Owner of the organization.
# An organization API key is refused. Teams can be managed with the API key of the organization.
provider "allquiet" {
  alias   = "owner"
  api_key = var.owner_personal_access_token
}

variable "owner_personal_access_token" {
  type      = string
  sensitive = true
}

locals {
  organization_id = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
}

resource "allquiet_team" "platform" {
  display_name = "Platform"
}

resource "allquiet_organization_scim" "example" {
  provider        = allquiet.owner
  organization_id = local.organization_id
}

data "allquiet_organization_scim_groups" "engineering" {
  provider        = allquiet.owner
  organization_id = local.organization_id
  display_name    = "Engineering"
}

# Applying the mapping changes memberships at once: read the plan first.
resource "allquiet_organization_scim_group_mapping" "example" {
  provider        = allquiet.owner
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
