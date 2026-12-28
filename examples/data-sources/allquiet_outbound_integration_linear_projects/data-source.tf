# A Linear integration that was connected in the web app
data "allquiet_outbound_integration" "linear" {
  display_name = "Linear"
  type         = "Linear"
}

data "allquiet_outbound_integration_linear_teams" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.linear.id
  search                  = "Shop"
}

# Read the projects of the Linear team
data "allquiet_outbound_integration_linear_projects" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.linear.id
  team_id                 = data.allquiet_outbound_integration_linear_teams.shop.teams[0].id
}

output "linear_project_id" {
  value = one([for project in data.allquiet_outbound_integration_linear_projects.shop.projects : project.id if project.name == "Checkout"])
}
