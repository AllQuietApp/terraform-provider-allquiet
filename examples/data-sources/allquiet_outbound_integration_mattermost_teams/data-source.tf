# The Mattermost integration has its server URL and bot token already
data "allquiet_outbound_integration" "mattermost" {
  display_name = "Mattermost"
  type         = "Mattermost"
}

data "allquiet_outbound_integration_mattermost_teams" "operations" {
  outbound_integration_id = data.allquiet_outbound_integration.mattermost.id
  search                  = "Operations"
}

# The value for mattermost_settings.selected_team_id of the integration
output "mattermost_team_id" {
  value = one([for team in data.allquiet_outbound_integration_mattermost_teams.operations.teams : team.id if team.name == "Operations"])
}
