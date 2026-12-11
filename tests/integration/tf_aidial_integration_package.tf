# A package whose deployments are out of alphabetical order: Core keeps the
# order, so the plan after apply must stay empty. The policy names it with
# `reference`, so the destroy order is checked too (Core answers 409 otherwise).
resource "aidial_package" "tf_aidial_integration_package" {
  bucket      = "platform"
  path        = "tf-aidial-ci-test-package"
  description = "CI package"
  deployments = ["tf-aidial-ci-model-b", "tf-aidial-ci-model-a"]
}

resource "aidial_policy" "tf_aidial_integration_package_policy" {
  bucket   = "platform"
  path     = "tf-aidial-ci-test-package-policy"
  kind     = "cap"
  quantity = "cost"
  per      = []
  object   = [aidial_package.tf_aidial_integration_package.reference]
  cost     = { month = 5 }
  subject  = [{ function = "TRUE", source = "sub" }]
}

data "aidial_package" "tf_aidial_integration_package" {
  bucket = aidial_package.tf_aidial_integration_package.bucket
  path   = aidial_package.tf_aidial_integration_package.path
}
