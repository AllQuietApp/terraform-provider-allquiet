data "allquiet_organization" "europe" {
  display_name = "Europe"
}

# List the users of the organization whose display name or email contains "millie"
data "allquiet_organization_users" "millie" {
  organization_id = data.allquiet_organization.europe.id
  search          = "millie"
}

# List every user of the organization
data "allquiet_organization_users" "all" {
  organization_id = data.allquiet_organization.europe.id
}

# The users the organization provisioned who have not confirmed their email address yet.
# For a user who is only a member, email_confirmed is empty.
output "unconfirmed_user_ids" {
  value = [for user in data.allquiet_organization_users.all.users : user.id if user.email_confirmed == false]
}
