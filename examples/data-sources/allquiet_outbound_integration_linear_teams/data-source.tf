# A Linear integration that was connected in the web app
data "allquiet_outbound_integration" "linear" {
  display_name = "Linear"
  type         = "Linear"
}

# Read the Linear teams whose name matches "Shop", with their workflow states
data "allquiet_outbound_integration_linear_teams" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.linear.id
  search                  = "Shop"
}

output "linear_team_id" {
  value = data.allquiet_outbound_integration_linear_teams.shop.teams[0].id
}

output "linear_completed_state_ids" {
  value = [for state in data.allquiet_outbound_integration_linear_teams.shop.teams[0].states : state.id if state.type == "completed"]
}
