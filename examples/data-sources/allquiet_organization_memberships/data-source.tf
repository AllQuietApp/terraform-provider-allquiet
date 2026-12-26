# Read all owners of the organization
data "allquiet_organization_memberships" "owners" {
  role = "Owner"
}
