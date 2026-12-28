# A Linear integration that was connected in the web app
data "allquiet_outbound_integration" "linear" {
  display_name = "Linear"
  type         = "Linear"
}

data "allquiet_outbound_integration_linear_teams" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.linear.id
  search                  = "Shop"
}

# Read the labels of the Linear team and of the workspace whose name matches "Bug"
data "allquiet_outbound_integration_linear_labels" "bug" {
  outbound_integration_id = data.allquiet_outbound_integration.linear.id
  team_id                 = data.allquiet_outbound_integration_linear_teams.shop.teams[0].id
  search                  = "Bug"
}

output "linear_label_ids" {
  value = data.allquiet_outbound_integration_linear_labels.bug.labels[*].id
}
