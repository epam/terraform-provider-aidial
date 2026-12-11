# A cap that applies to every deployment and caller: per is an empty list, which
# DIAL Core returns as [] and which must not plan a change.
resource "aidial_policy" "tf_aidial_integration_policy_cap" {
  bucket   = "platform"
  path     = "tf-aidial-ci-test-policy-cap"
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { day = 10 }
}

# A project policy: the folder of the path is its cost object.
resource "aidial_policy" "tf_aidial_integration_policy_budget" {
  bucket       = "platform"
  path         = "tf-aidial-ci-cost-object/tf-aidial-ci-test-policy-budget"
  kind         = "budget"
  quantity     = "cost"
  per          = ["subject"]
  object       = ["tf-aidial-ci-model-b", "tf-aidial-ci-model-a"]
  cost         = { day = 2, month = 20 }
  priority     = 5
  display_name = "CI budget"

  subject = [
    { function = "EQUAL", source = "roles", targets = ["ci-role"] },
  ]
}

# Applies a root budget to a cost object. Core needs a subject from the policy or the assignment.
resource "aidial_policy" "tf_aidial_integration_policy_root_budget" {
  bucket   = "platform"
  path     = "tf-aidial-ci-test-policy-root-budget"
  kind     = "budget"
  quantity = "cost"
  per      = []
  object   = ["*"]
  cost     = { month = 50 }
  priority = 1
}

resource "aidial_policy_assignment" "tf_aidial_integration_policy_assignment" {
  bucket       = "platform"
  path         = "tf-aidial-ci-assigned-cost-object/tf-aidial-ci-test-assignment"
  policy       = aidial_policy.tf_aidial_integration_policy_root_budget.path
  display_name = "CI assignment"
  ticket       = "CI-1"
  expires_at   = "2099-01-01T00:00:00Z"

  subject = [
    { function = "TRUE", source = "sub" },
  ]
}

data "aidial_policy" "tf_aidial_integration_policy_budget" {
  bucket = aidial_policy.tf_aidial_integration_policy_budget.bucket
  path   = aidial_policy.tf_aidial_integration_policy_budget.path
}

data "aidial_policy_assignment" "tf_aidial_integration_policy_assignment" {
  bucket = aidial_policy_assignment.tf_aidial_integration_policy_assignment.bucket
  path   = aidial_policy_assignment.tf_aidial_integration_policy_assignment.path
}
