# Read all types of outbound integrations
data "allquiet_outbound_integration_types" "all" {}

output "types_with_oauth" {
  value = [for type in data.allquiet_outbound_integration_types.all.types : type.id if type.connection_method == "OAuth"]
}
