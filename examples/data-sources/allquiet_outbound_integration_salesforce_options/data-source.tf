# A Salesforce integration that was connected in the web app
data "allquiet_outbound_integration" "salesforce" {
  display_name = "Salesforce"
  type         = "Salesforce"
}

# Read the case statuses, priorities, origins and fields
data "allquiet_outbound_integration_salesforce_options" "case" {
  outbound_integration_id = data.allquiet_outbound_integration.salesforce.id
}

output "salesforce_case_statuses" {
  value = data.allquiet_outbound_integration_salesforce_options.case.statuses[*].value
}
