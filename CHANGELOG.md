## 3.3.0 (Unreleased)

UPGRADE NOTES:

* **Minimum version for credentials.** The All Quiet API will stop returning credentials that you supply. From then on, a resource that holds one of the credentials below needs provider version 3.3.0 or later; an older version gets an error that asks you to upgrade. See the guide "Upgrading to version 3.3".
* The provider no longer reads these attributes back from All Quiet. The state keeps the value of your configuration:
  * `allquiet_outbound_integration`: `mattermost_settings.bot_token`, `mattermost_settings.slash_command_token`
  * `allquiet_integration`: `integration_settings.http_monitoring.basic_authentication_password`, `integration_settings.http_monitoring.bearer_authentication_token`, `webhook_authentication.bearer.token`
* After an import these attributes are empty until the next apply sets them from your configuration.
* Attributes that are new in this version are managed by Terraform from now on. If one of them was set in the web app on a resource that Terraform manages, the first plan after the upgrade shows it as a change, and applying resets it. The upgrade guide lists them.

FEATURES:

* **New Resource:** `allquiet_service_maintenance`. Applying a maintenance notifies the subscribers of the status pages. (ALL-3036)
* **New Resource:** `allquiet_organization` for sub-organizations. Set `organization_id` on the provider before you create the first one. (ALL-3033)
* **New Data Sources:** `allquiet_integration`, `allquiet_outbound_integration`, `allquiet_routing`, `allquiet_service`, `allquiet_status_page`, `allquiet_team_escalations`, `allquiet_organization`, `allquiet_organization_membership`, `allquiet_organization_memberships`, `allquiet_integration_types`, `allquiet_outbound_integration_types`, `allquiet_time_zones`, `allquiet_ip_addresses` and `allquiet_api_key`. (ALL-3033)
* **New Data Sources:** `allquiet_outbound_integration_slack_channels`, `allquiet_outbound_integration_discord_channels`, `allquiet_outbound_integration_mattermost_teams`, `allquiet_outbound_integration_mattermost_channels` and `allquiet_outbound_integration_teams_installation` list the channels and teams that a connected chat integration can post to. With an organization API key a private Slack channel comes without its name. (ALL-3239)
* **New Data Sources:** `allquiet_outbound_integration_confluence_sites`, `allquiet_outbound_integration_confluence_spaces`, `allquiet_outbound_integration_confluence_pages`, `allquiet_outbound_integration_notion_pages` and `allquiet_outbound_integration_google_drive_folders` list where a document integration can write. The integration must be connected in the web app first. (ALL-3241)
* **New Data Sources** for what the settings of a ticket integration refer to: `allquiet_outbound_integration_jira_resources`, `allquiet_outbound_integration_jira_projects`, `allquiet_outbound_integration_jira_labels`, `allquiet_outbound_integration_jira_create_meta`, `allquiet_outbound_integration_jira_options`, `allquiet_outbound_integration_linear_options`, `allquiet_outbound_integration_linear_teams`, `allquiet_outbound_integration_linear_projects`, `allquiet_outbound_integration_linear_labels`, `allquiet_outbound_integration_github_repositories`, `allquiet_outbound_integration_github_labels`, `allquiet_outbound_integration_gitlab_projects`, `allquiet_outbound_integration_gitlab_labels`, `allquiet_outbound_integration_salesforce_record_types`, `allquiet_outbound_integration_salesforce_queues` and `allquiet_outbound_integration_salesforce_options`. They read from the tool, so the integration must be connected in the web app first. (ALL-3240)

ENHANCEMENTS:

* provider: `organization_id` (or the environment variable `ALLQUIET_ORGANIZATION_ID`), needed when the API key covers several organizations. (ALL-3033)
* resource/allquiet_outbound_integration: read-only attributes `has_valid_configuration`, `is_connected`, `installed_at`, `connected_account_id`, `connected_account_name` and `connected_account_url`. (ALL-3034)
* resource/allquiet_team_membership, resource/allquiet_organization_membership: `email` as an alternative to `user_id`, which also invites people without an account. (ALL-3033)
* data-source/allquiet_team, data-source/allquiet_teams: `time_zone_id` and `labels` are filled, and `incident_engagement_report_settings` and `calendar_publishing_settings` are new. (ALL-3033)
* data-source/allquiet_user, data-source/allquiet_users: `phone_number` and `time_zone_id`. (ALL-3033)
* resource/allquiet_routing: condition `services`, `ignore_case` on attribute conditions, and actions `comment`, `message_is_public` and `delete_in_relative_in_seconds`. (ALL-3033)
* resource/allquiet_outbound_integration: `anonymize_outbound_logs`, `slack_settings.disable_tag_on_call_members_in_on_call_message` and the read-only `mattermost_settings.slash_command_url`. (ALL-3033)
* resource/allquiet_integration: `integration_settings.http_monitoring.log_response_body`. (ALL-3033)
* resource/allquiet_outbound_integration: `webhook_settings` (template, model and signing of a webhook) and `servicenow_settings` (connection and field mapping). `webhook_settings.signing_secret` and `servicenow_settings.password` are write-only. Without the block Terraform leaves the settings as they are in All Quiet. The data source shows both without the credentials. (ALL-3238)
* resource/allquiet_outbound_integration: `discord_settings` (the channels of a Discord integration, which All Quiet accepts once the integration is connected) and `teams_settings` (channels, read-only messages, tagging and dedicated channels of a Microsoft Teams integration, which is imported because only installing the app in Microsoft Teams creates it). Without the block Terraform leaves the settings as they are in All Quiet. (ALL-3239)
* resource/allquiet_outbound_integration: `mattermost_settings.dedicated_channel` for a dedicated Mattermost channel per incident. Without the block Terraform leaves the dedicated channels as they are in All Quiet; set `is_enabled` to false to switch them off. (ALL-3239)
* resource/allquiet_outbound_integration: `confluence_settings` (site, space and page), `notion_settings` (page), `google_docs_settings` and `google_sheets_settings` (Google Drive folder). Without the block Terraform leaves the settings as they are in All Quiet; an empty block empties them. The data source shows them. (ALL-3241)
* resource/allquiet_outbound_integration: `jira_settings`, `linear_settings`, `github_settings`, `gitlab_settings` and `salesforce_settings` (project or repository, field and state mapping, and which issues or cases create an incident). Without the block Terraform leaves the settings as they are in All Quiet. Custom fields of Jira need a connected integration. The data source shows the blocks as well. (ALL-3240)
* resource/allquiet_on_call_override: `escalation_tier`. (ALL-3033)
* resource/allquiet_team, resource/allquiet_user: `calendar_publishing_settings`. (ALL-3033)
* resource/allquiet_user: `user_name`, which can only be set when the user is created. (ALL-3033)
* provider: `api_key` is marked sensitive, so Terraform no longer shows a key that is written in the configuration. (ALL-3033)
* resource/allquiet_team_escalations: `repeats` of a tier and of `tier_settings` accept 0 to 99. (ALL-3035)

BUG FIXES:

* resource/allquiet_outbound_integration: an attribute of `slack_settings.dedicated_channel` that the configuration leaves out is no longer sent as false, 0 or an empty list when the dedicated channel is first configured, so All Quiet uses its own value: `is_private` and `invite_on_call_members` true, `archive_on_resolve` false, `severities` Critical. Before, such a configuration created public channels without inviting the on-call members, or was refused when `archive_on_resolve` was left out. A dedicated channel that already exists keeps its stored values; set `is_private` and `invite_on_call_members` in the configuration to change them. (ALL-3239)
* resource/allquiet_outbound_integration: the descriptions of the `dedicated_channel` attributes of Slack, Mattermost and Microsoft Teams no longer say "Defaults to". The named value is used when the dedicated channel is first configured; left out later, the stored value is kept. (ALL-3239)
* data-source/allquiet_outbound_integration_mattermost_channels, data-source/allquiet_outbound_integration_mattermost_teams: an empty page no longer ends the lookup while All Quiet says that there is more. Before, the list could be incomplete without an error. (ALL-3239)
* data sources: an answer in which All Quiet reports a refusal with a success status is an error with the reason of All Quiet. Before, a lookup such as `allquiet_outbound_integration_github_repositories` read it as an empty list. (ALL-3240)
* resource/allquiet_outbound_integration: `triggers_only_on_forwarded` and `skip_updating_after_forwarding` are sent only when the configuration sets them. Before, every update of the integration reset a value that was set in the web app. (ALL-3033)
* resource/allquiet_integration_maintenance_window, resource/allquiet_on_call_override, resource/allquiet_routing: a time whose fraction of a second ends in a zero, such as `2035-01-13T22:00:00.000Z`, or has more digits than All Quiet returns, is refused when planning. Before, the apply failed after the resource was created, and every further apply deleted and created it again. A time that applied before is still accepted; write a time as `YYYY-MM-DDTHH:MM:SSZ`. (ALL-3036)
