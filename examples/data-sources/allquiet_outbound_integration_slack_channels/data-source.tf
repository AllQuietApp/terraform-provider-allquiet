# The Slack integration was created and connected to Slack before
data "allquiet_outbound_integration" "slack" {
  display_name = "Slack"
  type         = "Slack"
}

data "allquiet_outbound_integration_slack_channels" "all" {
  outbound_integration_id = data.allquiet_outbound_integration.slack.id
}

# With an organization API key a private channel has no name here: select it by its id
output "public_channel_ids_by_name" {
  value = { for channel in data.allquiet_outbound_integration_slack_channels.all.channels : channel.name => channel.id if !channel.is_anonymized }
}
