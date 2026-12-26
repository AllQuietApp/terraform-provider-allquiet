# Read an inbound integration by display name
data "allquiet_integration" "datadog" {
  display_name = "Datadog"
}

# Narrow it down when several teams use the same name
data "allquiet_team" "shop" {
  display_name = "Shop"
}

data "allquiet_integration" "shop_datadog" {
  display_name = "Datadog"
  team_id      = data.allquiet_team.shop.id
}
