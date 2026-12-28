# A Salesforce integration that was connected in the web app
data "allquiet_outbound_integration" "salesforce" {
  display_name = "Salesforce"
  type         = "Salesforce"
}

# Read the case record types whose name contains "Support"
data "allquiet_outbound_integration_salesforce_record_types" "support" {
  outbound_integration_id = data.allquiet_outbound_integration.salesforce.id
  search                  = "Support"
}

output "salesforce_record_type_id" {
  value = data.allquiet_outbound_integration_salesforce_record_types.support.record_types[0].id
}
