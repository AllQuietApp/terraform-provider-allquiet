# The Confluence integration was connected in the web app
data "allquiet_outbound_integration" "confluence" {
  display_name = "Confluence"
  type         = "Confluence"
}

data "allquiet_outbound_integration_confluence_sites" "all" {
  outbound_integration_id = data.allquiet_outbound_integration.confluence.id
}

output "confluence_cloud_id" {
  value = one([for site in data.allquiet_outbound_integration_confluence_sites.all.sites : site.id if site.name == "example"])
}
