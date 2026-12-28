# The Discord integration was created and connected to Discord before
data "allquiet_outbound_integration" "discord" {
  display_name = "Discord"
  type         = "Discord"
}

data "allquiet_outbound_integration_discord_channels" "all" {
  outbound_integration_id = data.allquiet_outbound_integration.discord.id
}

# The values for discord_settings.selected_channel_ids of the integration
output "alert_channel_ids" {
  value = flatten([
    for server in data.allquiet_outbound_integration_discord_channels.all.servers :
    [for channel in server.channels : channel.id if channel.name == "alerts"]
  ])
}
