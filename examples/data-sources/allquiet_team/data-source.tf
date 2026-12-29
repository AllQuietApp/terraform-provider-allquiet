# Read a team by display name
data "allquiet_team" "test" {
  display_name = "(TF Acceptance Test) Team"
}

output "team_organization_id" {
  value = data.allquiet_team.test.organization_id
}
