# The DIAL Core policy API is a preview and may change.

# A cap for everybody: per = [] means one amount for all callers and deployments.
resource "aidial_policy" "daily_cap" {
  bucket   = "platform"
  path     = "daily-cap"
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { day = 100 }
}

# A project budget: the folder of the path ("team-a") is its cost object.
# A budget needs a priority; a cap must not have one.
resource "aidial_policy" "team_budget" {
  bucket       = "platform"
  path         = "team-a/monthly-budget"
  kind         = "budget"
  quantity     = "cost"
  per          = ["subject"]
  object       = ["gpt-4o", "gpt-4o-mini"]
  cost         = { day = 20, month = 400 }
  priority     = 10
  display_name = "Team A monthly budget"

  subject = [
    { function = "EQUAL", source = "roles", targets = ["team-a"] },
  ]
}
