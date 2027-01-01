# Single sign-on is set up with the personal access token of an Owner of the organization.
# An organization API key is refused.
provider "allquiet" {
  alias   = "owner"
  api_key = var.owner_personal_access_token
}

variable "owner_personal_access_token" {
  type      = string
  sensitive = true
}

variable "identity_provider_client_secret" {
  type      = string
  sensitive = true
}

variable "zone_ids" {
  type        = map(string)
  description = "The DNS zone of each domain"
}

locals {
  domains = ["example.com", "example.org"]
}

resource "allquiet_organization_single_sign_on" "example" {
  provider = allquiet.owner

  organization_id          = "f4cfb2c0-3e5a-4f6b-9a66-0d7c2f0d5a11"
  authority                = "https://login.example.com/"
  client_id                = "all-quiet"
  client_secret            = var.identity_provider_client_secret
  client_secret_expires_at = "2030-01-01T00:00:00Z"
  domains                  = local.domains
  break_glass_emails       = ["owner@example.com"]
  scopes                   = ["openid", "profile", "email"]
}

# All Quiet approves the request once it finds these records and the break-glass users have confirmed
# their addresses. Use the configured domains as the keys: the values are known only after the apply.
# Any DNS provider works. This example uses Amazon Route 53.
resource "aws_route53_record" "all_quiet_domain_proof" {
  for_each = toset(local.domains)

  zone_id = var.zone_ids[each.key]
  name    = each.key
  type    = "TXT"
  ttl     = 300
  records = [allquiet_organization_single_sign_on.example.dns_txt_records[each.key]]
}

# "Pending" until the request is approved, "Active" from then on. Every plan reads it again.
output "single_sign_on_status" {
  value = allquiet_organization_single_sign_on.example.status
}
