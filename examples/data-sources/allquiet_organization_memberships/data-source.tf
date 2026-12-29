# Read all owners of the organization
data "allquiet_organization_memberships" "owners" {
  role = "Owner"
}

# The invitations that were sent to an address and are not accepted yet
data "allquiet_organization_memberships" "all" {
}

output "organization_invited_addresses" {
  value     = [for membership in data.allquiet_organization_memberships.all.organization_memberships : membership.email if membership.activated_at == null && membership.user_id == null]
  sensitive = true
}
