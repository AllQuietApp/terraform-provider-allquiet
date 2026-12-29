---
page_title: "Upgrading to version 3.3"
description: |-
  Credentials that you supply are write-only.
---

# Upgrading to version 3.3

The All Quiet API will stop returning credentials that you supply. Version 3.3 of the provider is ready for this change. **Upgrade before the API changes:** an older version then gets an error on every resource that holds one of these credentials. The error names the version to upgrade to, and nothing is changed in All Quiet.

- Versions 3.0 to 3.2 get the error on every plan, apply, import and destroy of such a resource.
- Versions before 3.0 still read such a resource, plan to set its credential again, and get the error when they apply.

| Resource | Attributes |
| --- | --- |
| `allquiet_outbound_integration` | `mattermost_settings.bot_token`, `mattermost_settings.slash_command_token` |
| `allquiet_integration` | `integration_settings.http_monitoring.basic_authentication_password`, `integration_settings.http_monitoring.bearer_authentication_token`, `webhook_authentication.bearer.token` |

```terraform
terraform {
  required_providers {
    allquiet = {
      source  = "AllQuietApp/allquiet"
      version = ">= 3.3.0"
    }
  }
}
```

## What changes

- An unchanged configuration has no changes in the plan after the upgrade, unless somebody set one of the [attributes that are new in this version](#attributes-that-are-new-in-version-33) in the web app.
- The state holds the credential from your configuration. A value that somebody replaced in the web app is not noticed. A value that somebody removed there is noticed once the API has changed, and the next apply sets it again.
- Removing a credential from the configuration clears it in All Quiet.
- After `terraform import` the credential is empty in the state. The next plan shows it as a change, and applying sets it from your configuration.
- With `ignore_changes` on one of these credentials, Terraform keeps sending the value from the state with every update of the resource. The state no longer follows All Quiet, so a value that somebody replaced in the web app is overwritten with the older one. Put the current value into your configuration and remove `ignore_changes`.

## The order of `data.allquiet_users`

The data source `allquiet_users` returns the users ordered by display name, then id. Before, All Quiet returned them in no fixed order, so the order could differ from one plan to the next.

A configuration that takes a user by its position, such as `data.allquiet_users.example.users[0]`, may get another user after the upgrade. Do not rely on the position: select the user by email or id, for example with the data source `allquiet_user` and its `email`.

## Membership lists hold invitations by email

The data sources `allquiet_team_memberships` and `allquiet_organization_memberships` now also list invitations that were sent to an email address and are not accepted yet. Such an entry has `email`, which is sensitive, and its `user_id` is null.

A `for_each` or a list that is built from the `user_id` of every entry must leave these entries out, otherwise it holds a null and the plan fails or changes:

```terraform
locals {
  member_user_ids = [
    for membership in data.allquiet_team_memberships.of_team.team_memberships : membership.user_id
    if membership.user_id != null
  ]
}
```

## Attributes that are new in version 3.3

Until now the provider left these settings alone, so a value from the web app stayed. From this version on Terraform manages them. If one of them was set in the web app on a resource that Terraform manages, the first plan after the upgrade shows it as a change, and applying resets it. Read that plan before you apply, and add the attribute to your configuration to keep the value.

| Resource | Attributes |
| --- | --- |
| `allquiet_routing` | `rules.conditions.services`, `rules.conditions.attributes.ignore_case`, `rules.actions.comment`, `rules.actions.message_is_public`, `rules.actions.delete_in_relative_in_seconds` |
| `allquiet_integration` | `integration_settings.http_monitoring.log_response_body` |
| `allquiet_outbound_integration` | `slack_settings.disable_tag_on_call_members_in_on_call_message` |
| `allquiet_on_call_override` | `escalation_tier` |

`sort_order` of `allquiet_routing` is new as well, and it is the exception: while your configuration leaves it out, a routing keeps the number it has in All Quiet, also one that was set in the web app. The plan after the upgrade shows no change for it.

The same holds for `on_call_reminder` and `on_call_reminder_push` of `allquiet_user`: while your configuration leaves them out, a user keeps the reminders that are stored in All Quiet, also a choice the user made in the app, and the provider sends nothing for them.
