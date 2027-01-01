# The API key of the provider must be a key of the organization itself: not restricted to teams and,
# when it has scopes, with the scope for single sign-on and SCIM setup.
data "allquiet_organization_scim_groups" "all" {
  organization_id = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
}

data "allquiet_organization_scim_groups" "engineering" {
  organization_id = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
  display_name    = "Engineering"
}
