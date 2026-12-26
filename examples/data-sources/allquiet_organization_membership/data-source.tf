data "allquiet_user" "millie" {
  email = "millie@example.com"
}

# Read the role of a user in the organization of the provider
data "allquiet_organization_membership" "millie" {
  user_id = data.allquiet_user.millie.id
}
