# The Mattermost integration has its server URL and bot token already
data "allquiet_outbound_integration" "mattermost" {
  display_name = "Mattermost"
  type         = "Mattermost"
}

data "allquiet_outbound_integration_mattermost_channels" "alerts" {
  outbound_integration_id = data.allquiet_outbound_integration.mattermost.id
  team_id                 = "h9c4x7m2kq8w3n5t6r1yb0zdfa"
  search                  = "alerts"
}

# The values for mattermost_settings.selected_channel_ids of the integration
output "mattermost_channel_ids" {
  value = [for channel in data.allquiet_outbound_integration_mattermost_channels.alerts.channels : channel.id if !channel.is_archived]
}
