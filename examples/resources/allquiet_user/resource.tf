resource "allquiet_user" "millie_brown" {
  display_name = "Millie Bobby Brown"
  email        = "acceptance-tests+millie@allquiet.app"
}

resource "allquiet_user" "taylor" {
  display_name                              = "Taylor Swift"
  email                                     = "acceptance-tests+taylor@allquiet.app"
  disable_weekly_incident_engagement_report = true
}

# Phone numbers and incident notification settings have moved to the
# `allquiet_user_incident_notification_settings` resource. See its example for usage.

# The reminders before an on-call shift: by email and as a push notification of the mobile app.
# Left out, a new user gets both and an existing user keeps what is stored.
resource "allquiet_user" "ada" {
  display_name          = "Ada Lovelace"
  email                 = "acceptance-tests+ada@allquiet.app"
  on_call_reminder      = false
  on_call_reminder_push = true
}
