# A Jira integration that was connected in the web app
data "allquiet_outbound_integration" "jira" {
  display_name = "Jira"
  type         = "Jira"
}

data "allquiet_outbound_integration_jira_resources" "sites" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
}

# Read the labels Jira suggests for "incident"
data "allquiet_outbound_integration_jira_labels" "incident" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
  cloud_id                = data.allquiet_outbound_integration_jira_resources.sites.resources[0].id
  search                  = "incident"
}

output "jira_labels" {
  value = data.allquiet_outbound_integration_jira_labels.incident.labels
}
