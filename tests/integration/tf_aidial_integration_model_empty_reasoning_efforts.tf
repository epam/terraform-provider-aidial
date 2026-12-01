# features.reasoning_efforts = [] must apply cleanly and plan empty afterwards: DIAL Core
# omits an empty list, and the provider keeps the configured empty set instead of null.
resource "aidial_model" "tf_aidial_integration_model_empty_reasoning_efforts" {
  bucket       = "platform"
  path         = "tf-aidial-ci-test-model-empty-reasoning-efforts"
  name         = "tf-aidial-ci-test-model-empty-reasoning-efforts"
  type         = "CHAT"
  display_name = "tf-dial Terraform Test Model"
  endpoint     = "https://example.invalid/v1/chat/completions"

  features = {
    allow_resume      = true
    reasoning_efforts = []
  }
}
