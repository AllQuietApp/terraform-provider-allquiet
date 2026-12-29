variable "root_organization_id" {
  type = string
}

# The provider for everything in the root organization.
provider "allquiet" {
  organization_id = var.root_organization_id
}

resource "allquiet_organization" "europe" {
  display_name = "Europe"

  lifecycle {
    prevent_destroy = true
  }
}

# The provider for everything in the sub-organization.
provider "allquiet" {
  alias           = "europe"
  organization_id = allquiet_organization.europe.id
}

resource "allquiet_team" "berlin" {
  provider     = allquiet.europe
  display_name = "Berlin"
}

# What All Quiet reports about the organization
output "europe_belongs_to" {
  value = allquiet_organization.europe.root_organization_display_name
}
