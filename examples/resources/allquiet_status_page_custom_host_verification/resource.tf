resource "allquiet_status_page" "public" {
  custom_host_settings = {
    host = "status.example.com"
  }
  display_name                = "Public Status Page"
  public_title                = "Public Status Page"
  history_in_days             = 30
  disable_public_subscription = false
}

locals {
  # Select a record by its purpose. The names and values are known once the status page is created,
  # so do not use them as the keys of a for_each.
  dns_records = allquiet_status_page.public.custom_host_settings.dns_records
  routing     = [for record in local.dns_records : record if record.purpose == "Routing"][0]
  ownership   = [for record in local.dns_records : record if record.purpose == "OwnershipVerification"][0]
  certificate = [for record in local.dns_records : record if record.purpose == "SslValidation"][0]
}

# Any DNS provider works. This example uses Amazon Route 53.
resource "aws_route53_record" "routing" {
  zone_id = var.zone_id
  name    = local.routing.name
  type    = "CNAME"
  ttl     = 300
  records = [local.routing.value]
}

resource "aws_route53_record" "ownership" {
  zone_id = var.zone_id
  name    = local.ownership.name
  type    = "TXT"
  ttl     = 300
  records = [local.ownership.value]
}

resource "aws_route53_record" "certificate" {
  zone_id = var.zone_id
  name    = local.certificate.name
  type    = "TXT"
  ttl     = 300
  records = [local.certificate.value]
}

# Waits until the host is active
resource "allquiet_status_page_custom_host_verification" "public" {
  status_page_id = allquiet_status_page.public.id
  host           = allquiet_status_page.public.custom_host_settings.host

  depends_on = [
    aws_route53_record.routing,
    aws_route53_record.ownership,
    aws_route53_record.certificate,
  ]
}
