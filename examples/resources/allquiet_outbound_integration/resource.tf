resource "allquiet_team" "root" {
  display_name = "Root"
}

resource "allquiet_team" "engineering" {
  display_name = "Engineering"
}

resource "allquiet_outbound_integration" "slack" {
  display_name = "My Slack Integration"
  team_id      = allquiet_team.root.id
  type         = "Slack"
}

resource "allquiet_outbound_integration" "notion" {
  display_name = "My Notion Integration"
  team_id      = allquiet_team.root.id
  type         = "Notion"
}

resource "allquiet_outbound_integration" "notion_directly" {
  display_name               = "My Notion Integration (Directly)"
  team_id                    = allquiet_team.root.id
  type                       = "Notion"
  triggers_only_on_forwarded = false
}

resource "allquiet_outbound_integration" "slack_selected_teams" {
  display_name               = "My Slack Integration (Selected Teams)"
  team_id                    = allquiet_team.root.id
  type                       = "Slack"
  triggers_only_on_forwarded = false
  team_connection_settings = {
    team_connection_mode = "SelectedTeams"
    team_ids             = [allquiet_team.root.id, allquiet_team.engineering.id]
  }
}

resource "allquiet_outbound_integration" "webhook" {
  display_name                   = "My Webhook Integration"
  team_id                        = allquiet_team.root.id
  type                           = "Webhook"
  triggers_only_on_forwarded     = true
  skip_updating_after_forwarding = true
}

resource "allquiet_outbound_integration" "slack_with_channels" {
  display_name = "My Slack Integration (With Channels)"
  team_id      = allquiet_team.root.id
  type         = "Slack"

  slack_settings = {
    selected_channel_ids               = ["C1234567890", "C0987654321"]
    tag_on_call_members                = true
    is_slack_message_payload_read_only = false
    hide_activity_history              = false
  }
}

resource "allquiet_outbound_integration" "slack_critical_only" {
  display_name = "My Slack Integration (Critical Only)"
  team_id      = allquiet_team.root.id
  type         = "Slack"

  slack_settings = {
    severity_based_channel_settings = {
      selected_channel_ids_minor    = []
      selected_channel_ids_warning  = []
      selected_channel_ids_critical = ["C3333333333"]
    }
  }
}

resource "allquiet_outbound_integration" "slack_with_severity_channels" {
  display_name = "My Slack Integration (Severity-Based Channels)"
  team_id      = allquiet_team.root.id
  type         = "Slack"

  slack_settings = {
    severity_based_channel_settings = {
      selected_channel_ids_minor    = ["C1111111111"]
      selected_channel_ids_warning  = ["C2222222222"]
      selected_channel_ids_critical = ["C3333333333"]
    }
  }
}

resource "allquiet_outbound_integration" "slack_with_reminders" {
  display_name = "My Slack Integration (With Reminders)"
  team_id      = allquiet_team.root.id
  type         = "Slack"

  slack_settings = {
    on_call_reminder_schedule_settings = {
      run_time     = "09:00"
      days_of_week = ["mon", "wed", "fri"]
    }
    on_call_reminder_channel_ids = ["C4444444444"]
    tag_on_call_members          = true
  }
}

resource "allquiet_outbound_integration" "slack_full_config" {
  display_name = "My Slack Integration (Full Config)"
  team_id      = allquiet_team.root.id
  type         = "Slack"

  slack_settings = {
    selected_channel_ids = ["C5555555555"]
    on_call_reminder_schedule_settings = {
      run_time     = "08:00"
      days_of_week = ["mon", "tue", "wed", "thu", "fri"]
    }
    on_call_reminder_channel_ids       = ["C6666666666"]
    tag_on_call_members                = true
    is_slack_message_payload_read_only = false
    hide_activity_history              = true
    dedicated_channel = {
      is_enabled               = true
      severities               = ["Critical", "Warning"]
      channel_name_prefix      = "inc"
      is_private               = true
      invite_on_call_members   = true
      archive_on_resolve       = true
      archive_delay_in_seconds = 3600
    }
  }
}

resource "allquiet_outbound_integration" "mattermost" {
  display_name = "My Mattermost Integration"
  team_id      = allquiet_team.root.id
  type         = "Mattermost"

  # Mattermost team and channel ids contain letters and numbers only.
  mattermost_settings = {
    send_incidents_to_mattermost     = true
    create_incidents_from_mattermost = false
    base_url                         = "https://mattermost.com"
    selected_team_id                 = "h9c4x7m2kq8w3n5t6r1yb0zdfa"
    selected_channel_ids             = ["a3k8m1q7x2w9n4t6r5y0b8zdfc", "p6d2j9s4f7g1h3k5l8z0x2c4vb"]
    is_message_read_only             = false
  }
}

resource "allquiet_outbound_integration" "mattermost_severity_channels" {
  display_name = "My Mattermost Integration (Severity-Based Channels)"
  team_id      = allquiet_team.root.id
  type         = "Mattermost"

  mattermost_settings = {
    send_incidents_to_mattermost     = true
    create_incidents_from_mattermost = false
    base_url                         = "https://mattermost.com"
    selected_team_id                 = "h9c4x7m2kq8w3n5t6r1yb0zdfa"
    severity_based_channel_settings = {
      selected_channel_ids_minor    = ["m4n7b2v9c1x6z3l8k5j0h2g4fd"]
      selected_channel_ids_warning  = ["w8e3r6t1y9u4i7o2p5a0s3d6fg"]
      selected_channel_ids_critical = ["c5v1b8n3m6q2w9e4r7t0y3u6ip"]
    }
  }
}
resource "allquiet_outbound_integration" "zapier" {
  display_name = "My Zapier Integration"
  team_id      = allquiet_team.root.id
  type         = "Zapier"
}

# The request a webhook integration sends, and how it is signed
resource "allquiet_outbound_integration" "webhook_with_template" {
  display_name = "My Webhook Integration (With Template)"
  team_id      = allquiet_team.root.id
  type         = "Webhook"

  webhook_settings = {
    template = jsonencode({
      method  = "POST"
      url     = "https://hooks.example.com/incidents/{{id}}"
      headers = { "Content-Type" = "application/json" }
      body    = { json = { title = "{{title}}", link = "{{url}}" } }
    })
    model = jsonencode({
      id    = "81cd20be-5837-4dd8-a951-2207a025a231"
      title = "Disk full"
      url   = "https://example.com/incidents/81cd20be-5837-4dd8-a951-2207a025a231"
    })
    signing_method = "HMAC_SHA256_AllQuiet"
    signing_secret = "EXAMPLE_SECRET_SIGNING"
  }
}

resource "allquiet_outbound_integration" "servicenow" {
  display_name = "My ServiceNow Integration"
  team_id      = allquiet_team.root.id
  type         = "ServiceNow"

  servicenow_settings = {
    username                    = "allquiet.integration"
    password                    = "EXAMPLE_SECRET_SERVICENOW"
    table_name                  = "incident"
    issue_update_resolved_state = "6"
    issue_update_open_state     = "2"
    severity_for_critical       = "1"
    severity_for_warning        = "2"
    severity_for_minor          = "3"
  }
}

# A dedicated Mattermost channel per incident
resource "allquiet_outbound_integration" "mattermost_with_dedicated_channel" {
  display_name = "My Mattermost Integration (Dedicated Channels)"
  team_id      = allquiet_team.root.id
  type         = "Mattermost"

  mattermost_settings = {
    send_incidents_to_mattermost     = true
    create_incidents_from_mattermost = false
    base_url                         = "https://mattermost.com"
    selected_team_id                 = "h9c4x7m2kq8w3n5t6r1yb0zdfa"

    dedicated_channel = {
      is_enabled               = true
      severities               = ["Critical", "Warning"]
      channel_name_prefix      = "inc"
      is_private               = true
      invite_on_call_members   = true
      archive_on_resolve       = true
      archive_delay_in_seconds = 3600
    }
  }
}

# A Discord integration is created without channels. Connect it to Discord in the web app,
# then choose channels the bot can see (data source allquiet_outbound_integration_discord_channels).
resource "allquiet_outbound_integration" "discord" {
  display_name = "My Discord Integration"
  team_id      = allquiet_team.root.id
  type         = "Discord"

  discord_settings = {
    # selected_channel_ids = ["1234567890123456789"]
  }
}

# A Microsoft Teams or Google Chat integration is created from an installation of the All Quiet app. Add the app
# to a team in Microsoft Teams or to a Google Chat space first: the link in its welcome message ends with the
# installation id. Treat the id like a password and pass it in a sensitive variable.
#
# variable "teams_installation_id" {
#   type      = string
#   sensitive = true
# }
#
# variable "google_chat_installation_id" {
#   type      = string
#   sensitive = true
# }
#
# resource "allquiet_outbound_integration" "teams" {
#   display_name = "My Microsoft Teams Integration"
#   team_id      = allquiet_team.root.id
#   type         = "Teams"
#
#   teams_settings = {
#     installation_id     = var.teams_installation_id
#     tag_on_call_members = true
#   }
# }
#
# resource "allquiet_outbound_integration" "google_chat" {
#   display_name = "My Google Chat Integration"
#   team_id      = allquiet_team.root.id
#   type         = "GoogleChat"
#
#   google_chat_settings = {
#     installation_id = var.google_chat_installation_id
#   }
# }
#
# The channels of a Microsoft Teams integration come from the data source
# allquiet_outbound_integration_teams_installation, which also shows how to import an integration that exists already.

# Where the document integrations write. Connect each of them in the web app; the ids come from there
# or from the data sources allquiet_outbound_integration_confluence_*, _notion_pages and _google_drive_folders.
resource "allquiet_outbound_integration" "confluence" {
  display_name = "My Confluence Integration"
  team_id      = allquiet_team.root.id
  type         = "Confluence"

  confluence_settings = {
    cloud_id = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"
    space_id = "98306"
    page_id  = "131174"
  }
}

resource "allquiet_outbound_integration" "notion_with_page" {
  display_name = "My Notion Integration (With Page)"
  team_id      = allquiet_team.root.id
  type         = "Notion"

  notion_settings = {
    page_id = "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a"
  }
}

resource "allquiet_outbound_integration" "google_docs" {
  display_name = "My Google Docs Integration"
  team_id      = allquiet_team.root.id
  type         = "GoogleDocs"

  google_docs_settings = {
    drive_folder_id = "1AbCdEfGhIjKlMnOpQrStUvWxYz012345"
  }
}

resource "allquiet_outbound_integration" "google_sheets" {
  display_name = "My Google Sheets Integration"
  team_id      = allquiet_team.root.id
  type         = "GoogleSheets"

  google_sheets_settings = {
    drive_folder_id = "1AbCdEfGhIjKlMnOpQrStUvWxYz012345"
  }
}

# The ids of a ticket tool come from its data sources, for example allquiet_outbound_integration_jira_projects.
# They need the integration to be connected to the tool in the All Quiet web app first.
# All Quiet accepts the Jira site and project, and the GitHub repository, only from that connection:
# create the integration without them, connect it in the web app, then set them.
resource "allquiet_outbound_integration" "jira" {
  display_name = "My Jira Integration"
  team_id      = allquiet_team.root.id
  type         = "Jira"

  jira_settings = {
    # After the integration is connected to Jira, from the data sources
    # allquiet_outbound_integration_jira_resources and allquiet_outbound_integration_jira_projects:
    # cloud_id   = "11111111-2222-3333-4444-555555555555"
    # project_id = "10000"

    issue_create_type_id            = "10001"
    issue_update_resolved_status_id = "10003"
    issue_update_open_status_id     = "10002"
    resolve_status_ids              = ["10003"]
    issue_priority_id_critical      = "1"
    issue_priority_id_warning       = "3"
    issue_priority_id_minor         = "4"
    create_issue_enabled            = true
    create_issue_labels             = ["all-quiet"]
    severity_critical_priority_ids  = ["1", "2"]

    # Custom fields are checked against Jira, so they need a connected integration:
    # sync_custom_field_ids = ["customfield_10001"]
    # create_issue_custom_field_values = [
    #   { field_id = "customfield_10001", type = "Text", value = "Created by All Quiet" },
    #   { field_id = "customfield_10002", type = "OptionArray", values = ["10020", "10021"] },
    # ]
  }
}

resource "allquiet_outbound_integration" "linear" {
  display_name = "My Linear Integration"
  team_id      = allquiet_team.root.id
  type         = "Linear"

  linear_settings = {
    team_id                               = "9cfb482a-81e3-4154-b5b9-2c805e70a02d"
    issue_create_state_id                 = "0f4d3ba3-2a55-4a0b-9d0b-5f1c3d2f8a11"
    issue_update_resolved_state_id        = "5a1c0c4e-6f1c-4a7f-8a52-9e3b3f0c7d22"
    resolve_state_ids                     = ["5a1c0c4e-6f1c-4a7f-8a52-9e3b3f0c7d22"]
    priority_for_critical                 = 1
    priority_for_warning                  = 2
    priority_for_minor                    = 4
    create_issue_enabled                  = true
    create_issue_priorities               = [1, 2]
    incident_severity_critical_priorities = [1]
  }
}

resource "allquiet_outbound_integration" "github" {
  display_name = "My GitHub Integration"
  team_id      = allquiet_team.root.id
  type         = "GitHub"

  github_settings = {
    # After the GitHub App is installed for the integration, from the data source
    # allquiet_outbound_integration_github_repositories:
    # repository_id        = 123456789
    # repository_full_name = "example/shop"

    issue_create_state          = "open"
    issue_create_label_names    = ["incident"]
    issue_update_resolved_state = "closed"
    issue_update_open_state     = "open"
    resolve_state_names         = ["closed"]
    sync_comments_to_github     = true
  }
}

resource "allquiet_outbound_integration" "gitlab" {
  display_name = "My GitLab Integration"
  team_id      = allquiet_team.root.id
  type         = "GitLab"

  gitlab_settings = {
    project_path                = "example/shop"
    project_id                  = 123456
    issue_type                  = "incident"
    issue_create_label_names    = ["incident"]
    issue_update_resolved_state = "closed"
    issue_update_open_state     = "opened"
    resolve_state_names         = ["closed"]
    sync_comments_to_gitlab     = true
  }
}

resource "allquiet_outbound_integration" "salesforce" {
  display_name = "My Salesforce Integration"
  team_id      = allquiet_team.root.id
  type         = "Salesforce"

  salesforce_settings = {
    # Where the connection is authorized: the My Domain host of the organization, login.salesforce.com,
    # or test.salesforce.com for a sandbox
    login_host                       = "example.my.salesforce.com"
    case_create_status               = "New"
    case_create_origin               = "Web"
    case_priority_critical           = "High"
    case_priority_warning            = "Medium"
    case_priority_minor              = "Low"
    case_update_resolved_status      = "Closed"
    resolve_status_names             = ["Closed"]
    unresolve_status_names           = ["Working"]
    severity_critical_priority_names = ["High"]
    create_case_enabled              = true
    delete_case_action               = "Resolve"
  }
}
