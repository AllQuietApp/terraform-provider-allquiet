---
page_title: "Upgrading to version 3.3"
description: |-
  Credentials that you supply are write-only.
---

# Upgrading to version 3.3

The All Quiet API will stop returning credentials that you supply. Version 3.3 of the provider is ready for this change. **Upgrade before the API changes:** an older version then gets an error on every resource that holds one of these credentials.

| Resource | Attributes |
| --- | --- |
| `allquiet_outbound_integration` | `mattermost_settings.bot_token`, `mattermost_settings.slash_command_token` |
| `allquiet_integration` | `integration_settings.http_monitoring.basic_authentication_password`, `integration_settings.http_monitoring.bearer_authentication_token`, `webhook_authentication.bearer.token` |

```terraform
terraform {
  required_providers {
    allquiet = {
      source  = "allquiet/allquiet"
      version = ">= 3.3.0"
    }
  }
}
```

## What changes

- An unchanged configuration has no changes in the plan after the upgrade.
- The state holds the credential from your configuration. A value that somebody replaced in the web app is not noticed. A value that somebody removed there is noticed once the API has changed, and the next apply sets it again.
- Removing a credential from the configuration clears it in All Quiet.
- After `terraform import` the credential is empty in the state. The next plan shows it as a change, and applying sets it from your configuration.
