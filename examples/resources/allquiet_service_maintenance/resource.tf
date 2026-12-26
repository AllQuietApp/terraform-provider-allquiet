resource "allquiet_service" "payment_api" {
  display_name       = "Payment API"
  public_title       = "Payment API"
  public_description = "Payments"
}

resource "allquiet_service_maintenance" "database_upgrade" {
  display_name       = "Database upgrade"
  public_description = "We upgrade our database. Payments can be delayed by a few minutes."
  service_ids        = [allquiet_service.payment_api.id]
  start              = "2035-01-13T22:00:00Z"
  end                = "2035-01-14T02:00:00Z"
  time_zone_id       = "Europe/Berlin"
}
