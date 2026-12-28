# A Jira integration that was connected in the web app
data "allquiet_outbound_integration" "jira" {
  display_name = "Jira"
  type         = "Jira"
}

data "allquiet_outbound_integration_jira_resources" "sites" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
}

# Read the fields an issue of type 10001 in project 10000 can be created with
data "allquiet_outbound_integration_jira_create_meta" "bug" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
  cloud_id                = data.allquiet_outbound_integration_jira_resources.sites.resources[0].id
  project_id              = "10000"
  issue_type_id           = "10001"
}

output "jira_required_fields" {
  value = [for field in data.allquiet_outbound_integration_jira_create_meta.bug.fields : field.field_id if field.required]
}
