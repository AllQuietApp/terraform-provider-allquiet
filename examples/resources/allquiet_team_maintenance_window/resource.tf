resource "allquiet_team" "my_team" {
  display_name = "My Team"
}

# Puts the whole team into maintenance for a day
resource "allquiet_team_maintenance_window" "database_migration" {
  team_id = allquiet_team.my_team.id
  type    = "maintenance"
  start   = "2027-03-01T22:00:00Z"
  end     = "2027-03-02T22:00:00Z"
}

# Mutes only the first escalation tier of the team for two hours
resource "allquiet_team_maintenance_window" "load_test" {
  team_id         = allquiet_team.my_team.id
  type            = "muted"
  start           = "2027-03-05T08:00:00Z"
  end             = "2027-03-05T10:00:00Z"
  escalation_tier = 0
}
