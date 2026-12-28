# A Jira integration that was connected in the web app
data "allquiet_outbound_integration" "jira" {
  display_name = "Jira"
  type         = "Jira"
}

data "allquiet_outbound_integration_jira_resources" "sites" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
}

# Read the projects of the Jira site whose name matches "Shop"
data "allquiet_outbound_integration_jira_projects" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
  cloud_id                = data.allquiet_outbound_integration_jira_resources.sites.resources[0].id
  search                  = "Shop"
}

output "jira_project_id" {
  value = one([for project in data.allquiet_outbound_integration_jira_projects.shop.projects : project.id if project.key == "SHOP"])
}
