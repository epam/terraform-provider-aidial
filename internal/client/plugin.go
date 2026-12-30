package client

import (
	"context"
	"encoding/json"
)

// Plugin mirrors DIAL Core's Plugin: a named instance of plugin code, which
// Core loads from a jar at start, with the settings of that instance. A model,
// application or interceptor serves an interface through it with a
// `dial-plugin://<name>` base URL.
//
// `name` is not modelled: Core derives it from the path. GET also returns
// `status`, which is ignored. Core still reads the deprecated `type` as an alias
// of `pluginId` and rejects a body that has both, but never returns it, so it is
// not modelled either. `settings` is whatever the plugin code accepts, so it is
// kept as raw JSON; Core returns `{}` when none were stored.
type Plugin struct {
	PluginID string          `json:"pluginId"`
	Settings json.RawMessage `json:"settings,omitempty"`
}

func (c *Client) pluginURL(bucket, path string) string {
	return c.baseURL + "/v1/plugins/" + escapeSegment(bucket) + "/" + escapeSegment(path)
}

// GetPlugin reads a plugin. A 404 returns (nil, nil).
func (c *Client) GetPlugin(ctx context.Context, bucket, path string) (*Plugin, error) {
	return getResource[Plugin](ctx, c, c.pluginURL(bucket, path))
}

// SavePlugin creates or replaces a plugin. Core answers 422 when no loaded
// plugin code declares `pluginId` (unless soft validation is on) and when the
// plugin code rejects `settings`; the body of that answer is in the error.
func (c *Client) SavePlugin(ctx context.Context, bucket, path string, plugin *Plugin) error {
	return saveResource(ctx, c, c.pluginURL(bucket, path), plugin)
}

// DeletePlugin removes a plugin. A 404 is success. Core does not check whether
// a deployment still names the plugin in a `dial-plugin://` base URL.
func (c *Client) DeletePlugin(ctx context.Context, bucket, path string) error {
	return deleteResource(ctx, c, c.pluginURL(bucket, path))
}

func (c *Client) filePluginURL(name string) string {
	return c.baseURL + "/v1/admin/config/file/plugins/" + escapeSegment(name)
}

// GetFilePlugin reads a file-sourced plugin: one defined in DIAL Core's static
// configuration. The endpoint is read-only, so there is no Save or Delete. GET
// also returns `name` and `status`, which are ignored. A 404 returns (nil, nil).
func (c *Client) GetFilePlugin(ctx context.Context, name string) (*Plugin, error) {
	return getResource[Plugin](ctx, c, c.filePluginURL(name))
}
