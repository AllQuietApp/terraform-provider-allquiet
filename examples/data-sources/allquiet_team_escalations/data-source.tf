data "allquiet_team" "root" {
  display_name = "Root"
}

# Read the escalations of a team
data "allquiet_team_escalations" "root" {
  team_id = data.allquiet_team.root.id
}
