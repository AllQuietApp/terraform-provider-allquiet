# Setup
data "allquiet_team" "test" {
  display_name = "(TF Acceptance Test) Team"
}

data "allquiet_user" "test" {
  email = "acceptance-tests+millie@allquiet.app"
}

# Data sources
data "allquiet_team_memberships" "memberships_by_team" {
  team_id = data.allquiet_team.test.id
}

output "team_memberships_ids" {
  value = data.allquiet_team_memberships.memberships_by_team.team_memberships[*].id
}

# An invitation that was sent to an address and is not accepted yet has an email, which is sensitive, and no user
output "team_invited_addresses" {
  value     = [for membership in data.allquiet_team_memberships.memberships_by_team.team_memberships : membership.email if membership.user_id == null]
  sensitive = true
}
