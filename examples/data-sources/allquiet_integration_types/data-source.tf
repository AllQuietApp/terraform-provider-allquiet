# Read all types of inbound integrations
data "allquiet_integration_types" "all" {}

# Only the types that route phone calls
data "allquiet_integration_types" "call_routing" {
  category = "CallRoutingNumber"
}

# The types that have settings of their own, with the block of integration_settings that holds them
output "integration_settings_blocks" {
  value = { for type in data.allquiet_integration_types.all.types : type.id => type.settings_block if type.settings_block != null }
}
