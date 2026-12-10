# The DIAL Core router API is a preview and may change.
# A router declares interfaces, not an endpoint.
resource "aidial_router" "example" {
  bucket       = "platform"
  path         = "my-router"
  display_name = "Request router"
  description  = "Forwards each request to a deployment"
  mode         = "proxy"

  interfaces = {
    openaiChatCompletions = {
      base_url = "https://router.example.invalid/chat"
    }
  }
}

# A router in decision mode. DIAL Core accepts `decision` only with mode "decision".
resource "aidial_router" "deciding" {
  bucket = "platform"
  path   = "my-deciding-router"
  mode   = "decision"

  decision = {
    body          = true
    max_decisions = 3
    timeout_ms    = 500
  }

  interfaces = {
    openaiChatCompletions = {
      base_url = "https://router.example.invalid/chat"
    }
  }
}
