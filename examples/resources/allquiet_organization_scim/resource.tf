# The API key of the provider must be a key of the organization itself: not restricted to teams and,
# when it has scopes, with the scope for single sign-on and SCIM setup.
# The organization needs an active single sign-on first.
resource "allquiet_organization_scim" "example" {
  organization_id                   = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
  require_phone_number_confirmation = true
}

# Enter this URL at the identity provider, together with an API key of the organization.
output "scim_base_url" {
  value = allquiet_organization_scim.example.base_url
}
