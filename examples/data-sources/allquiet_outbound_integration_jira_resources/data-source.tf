# A Jira integration that was connected in the web app
data "allquiet_outbound_integration" "jira" {
  display_name = "Jira"
  type         = "Jira"
}

# Read the Jira sites the integration can reach
data "allquiet_outbound_integration_jira_resources" "sites" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
}

output "jira_cloud_id" {
  value = data.allquiet_outbound_integration_jira_resources.sites.resources[0].id
}
