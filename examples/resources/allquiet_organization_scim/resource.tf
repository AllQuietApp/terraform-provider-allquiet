# SCIM is set up with the personal access token of an Owner of the organization.
# An organization API key is refused.
provider "allquiet" {
  alias   = "owner"
  api_key = var.owner_personal_access_token
}

variable "owner_personal_access_token" {
  type      = string
  sensitive = true
}

# The organization needs an active single sign-on first.
resource "allquiet_organization_scim" "example" {
  provider = allquiet.owner

  organization_id                   = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
  require_phone_number_confirmation = true
}

# Enter this URL at the identity provider, together with an API key of the organization.
output "scim_base_url" {
  value = allquiet_organization_scim.example.base_url
}
