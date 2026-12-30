# Router in proxy mode, with interfaces (a router declares interfaces, not an endpoint).
resource "aidial_router" "tf_aidial_integration_router_proxy" {
  bucket       = "platform"
  path         = "tf-aidial-ci-test-router-proxy"
  description  = "CI router"
  display_name = "CI proxy router"
  mode         = "proxy"
  user_roles   = ["ci-role"]

  interfaces = {
    openaiChatCompletions = {
      base_url = "http://router.example.invalid/chat"
    }
    # Decision API, served from DIAL Core 0.51.10.
    typesafeSystemOne = {
      base_url = "http://router.example.invalid/systemone"
    }
  }

  default_headers = {
    "X-Team" = "ci"
  }
}

# Router in decision mode, with decision settings.
resource "aidial_router" "tf_aidial_integration_router_decision" {
  bucket       = "platform"
  path         = "tf-aidial-ci-test-router-decision"
  display_name = "CI decision router"
  mode         = "decision"

  decision = {
    body          = true
    max_decisions = 3
    timeout_ms    = 500
  }

  interfaces = {
    openaiChatCompletions = {
      base_url = "http://router.example.invalid/chat"
    }
  }
}

data "aidial_router" "tf_aidial_integration_router_decision" {
  bucket = aidial_router.tf_aidial_integration_router_decision.bucket
  path   = aidial_router.tf_aidial_integration_router_decision.path
}
