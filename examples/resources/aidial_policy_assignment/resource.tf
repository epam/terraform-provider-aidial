# The DIAL Core policy API is a preview and may change.

# A budget that is not tied to a cost object or a subject ...
resource "aidial_policy" "shared_budget" {
  bucket   = "platform"
  path     = "shared-budget"
  kind     = "budget"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { month = 1000 }
  priority = 5
}

# ... is applied to a cost object ("project-x") for the callers selected by `subject`.
# The path is <costObject>/<id>. The provider sends the cost object itself.
resource "aidial_policy_assignment" "project_x" {
  bucket       = "platform"
  path         = "project-x/shared-budget"
  policy       = aidial_policy.shared_budget.path
  display_name = "Project X"
  ticket       = "OPS-123"
  expires_at   = "2027-01-01T00:00:00Z"

  subject = [
    { function = "TRUE", source = "sub" },
  ]
}
