# SCIM groups are listed with the personal access token of an Owner of the organization.
# An organization API key is refused.
provider "allquiet" {
  alias   = "owner"
  api_key = var.owner_personal_access_token
}

variable "owner_personal_access_token" {
  type      = string
  sensitive = true
}

data "allquiet_organization_scim_groups" "all" {
  provider        = allquiet.owner
  organization_id = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
}

data "allquiet_organization_scim_groups" "engineering" {
  provider        = allquiet.owner
  organization_id = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
  display_name    = "Engineering"
}
