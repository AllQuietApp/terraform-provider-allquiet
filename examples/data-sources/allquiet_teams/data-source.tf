data "allquiet_teams" "teams_by_display_name" {
  display_name = "(TF Acceptance Test) Team"
}

data "allquiet_teams" "all_teams" {
}

output "team_ids" {
  value = data.allquiet_teams.teams_by_display_name.teams[*].id
}

output "team_display_names" {
  value = data.allquiet_teams.teams_by_display_name.teams[*].display_name
}

output "team_time_zone_ids" {
  value = data.allquiet_teams.teams_by_display_name.teams[*].time_zone_id
}
# Only the teams that carry at least one of these labels
data "allquiet_teams" "teams_by_label" {
  labels = ["platform", "database"]
}

# Only the teams of an organization in which the user of the API key is an administrator
data "allquiet_teams" "administered_teams" {
  organization_ids = [data.allquiet_teams.teams_by_display_name.teams[0].organization_id]
  role             = "Administrator"
}

output "team_organization_ids" {
  value = data.allquiet_teams.administered_teams.teams[*].organization_id
}
