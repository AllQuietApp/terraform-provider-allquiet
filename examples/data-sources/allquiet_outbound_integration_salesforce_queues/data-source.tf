# A Salesforce integration that was connected in the web app
data "allquiet_outbound_integration" "salesforce" {
  display_name = "Salesforce"
  type         = "Salesforce"
}

# Read the queues that can own a case
data "allquiet_outbound_integration_salesforce_queues" "all" {
  outbound_integration_id = data.allquiet_outbound_integration.salesforce.id
}

output "salesforce_queue_id" {
  value = one([for queue in data.allquiet_outbound_integration_salesforce_queues.all.queues : queue.id if queue.name == "First level"])
}
