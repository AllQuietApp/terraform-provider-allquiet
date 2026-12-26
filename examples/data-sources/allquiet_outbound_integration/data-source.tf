# Read an outbound integration that was connected in the web app
data "allquiet_outbound_integration" "slack" {
  display_name = "Slack"
  type         = "Slack"
}

output "slack_is_connected" {
  value = data.allquiet_outbound_integration.slack.is_connected
}
