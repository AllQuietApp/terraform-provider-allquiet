
# Read a user by email
data "allquiet_user" "test_by_email" {
  email = "acceptance-tests+millie@allquiet.app"
}

# Whether All Quiet reminds the user by email before an on-call shift starts
output "on_call_reminder_by_email" {
  value = data.allquiet_user.test_by_email.on_call_reminder
}
