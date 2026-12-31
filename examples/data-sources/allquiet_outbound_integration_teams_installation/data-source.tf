# A Microsoft Teams integration that exists already is imported to manage its settings. The state of an imported
# integration holds no installation id; teams_settings.installation_id can be left out.
locals {
  teams_integration_id = "81cd20be-5837-4dd8-a951-2207a025a231"
}

import {
  to = allquiet_outbound_integration.teams
  id = local.teams_integration_id
}

data "allquiet_outbound_integration_teams_installation" "connected" {
  outbound_integration_id = local.teams_integration_id
}

data "allquiet_team" "operations" {
  display_name = "Operations"
}

resource "allquiet_outbound_integration" "teams" {
  display_name = "Microsoft Teams"
  team_id      = data.allquiet_team.operations.id
  type         = "Teams"

  teams_settings = {
    channel_ids = [
      for channel in data.allquiet_outbound_integration_teams_installation.connected.channels : channel.id if channel.name == "Alerts"
    ]
    is_teams_message_payload_read_only = false
    tag_on_call_members                = true

    dedicated_channel = {
      is_enabled = true
      severities = ["Critical"]
    }
  }
}
