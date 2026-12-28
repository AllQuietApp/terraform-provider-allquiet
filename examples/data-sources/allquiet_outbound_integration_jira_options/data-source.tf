# A Jira integration that was connected in the web app
data "allquiet_outbound_integration" "jira" {
  display_name = "Jira"
  type         = "Jira"
}

data "allquiet_outbound_integration_jira_resources" "sites" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
}

# Read the issue types, statuses, priorities and fields of project 10000
data "allquiet_outbound_integration_jira_options" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.jira.id
  cloud_id                = data.allquiet_outbound_integration_jira_resources.sites.resources[0].id
  project_id              = "10000"
}

output "jira_bug_issue_type_id" {
  value = one([for issue_type in data.allquiet_outbound_integration_jira_options.shop.issue_types : issue_type.id if issue_type.name == "Bug"])
}

output "jira_done_status_ids_of_a_bug" {
  value = flatten([
    for issue_type in data.allquiet_outbound_integration_jira_options.shop.issue_type_statuses : [
      for status in issue_type.statuses : status.id if status.status_category.key == "done"
    ] if issue_type.name == "Bug"
  ])
}
