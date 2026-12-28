# A Linear integration that was connected in the web app
data "allquiet_outbound_integration" "linear" {
  display_name = "Linear"
  type         = "Linear"
}

# Read the issue priorities of the Linear workspace
data "allquiet_outbound_integration_linear_options" "workspace" {
  outbound_integration_id = data.allquiet_outbound_integration.linear.id
}

output "linear_urgent_priority" {
  value = one([for priority in data.allquiet_outbound_integration_linear_options.workspace.priorities : priority.priority if priority.label == "Urgent"])
}
