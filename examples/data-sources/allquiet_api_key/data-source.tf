# Read what the API key of the provider may access
data "allquiet_api_key" "current" {}

output "organizations" {
  value = data.allquiet_api_key.current.organizations[*].display_name
}
