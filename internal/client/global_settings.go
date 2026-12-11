package client

import "context"

// globalSettingsPath is the only path DIAL Core accepts for global settings:
// the document is a singleton.
const globalSettingsPath = "global"

// GlobalSettings mirrors DIAL Core's GlobalSettings, the singleton document of
// Core-wide settings (a preview API). Optional fields are pointers so that
// "not set" (nil, omitted from the request) stays distinct from an explicit
// empty value. Core replaces the whole document on PUT, so fields that are not
// modelled here are dropped on save and ignored on read.
//
// Keys are camelCase, as in the OpenAPI document.
type GlobalSettings struct {
	GlobalInterceptors  *[]string              `json:"globalInterceptors,omitempty"`
	RetriableErrorCodes *[]int64               `json:"retriableErrorCodes,omitempty"`
	RateLimitSchedule   *RateLimitSchedule     `json:"rateLimitSchedule,omitempty"`
	SpendingLimits      *SpendingLimits        `json:"spendingLimits,omitempty"`
	Analytics           *GlobalAnalyticsConfig `json:"analytics,omitempty"`
}

// RateLimitSchedule is when and in which timezone Core resets rate limits.
type RateLimitSchedule struct {
	ResetTime    *string `json:"resetTime,omitempty"`
	Timezone     *string `json:"timezone,omitempty"`
	WeekStartDay *string `json:"weekStartDay,omitempty"`
}

// SpendingLimits configures spending-limit enforcement.
type SpendingLimits struct {
	DefaultCostObject   *string `json:"defaultCostObject,omitempty"`
	Mode                *string `json:"mode,omitempty"`
	AutoBudgetSelection *bool   `json:"autoBudgetSelection,omitempty"`
	BudgetMandatory     *bool   `json:"budgetMandatory,omitempty"`
}

// GlobalAnalyticsConfig is the analytics part of the global settings.
type GlobalAnalyticsConfig struct {
	SecuredSubject *[]GlobalSettingsRule `json:"securedSubject,omitempty"`
}

// GlobalSettingsRule is one rule of analytics.securedSubject.
type GlobalSettingsRule struct {
	Function *string   `json:"function,omitempty"`
	Source   *string   `json:"source,omitempty"`
	Targets  *[]string `json:"targets,omitempty"`
}

func (c *Client) globalSettingsURL(bucket string) string {
	return c.baseURL + "/v1/settings/" + escapeSegment(bucket) + "/" + globalSettingsPath
}

// GetGlobalSettings reads the API-managed global settings. A 404 returns (nil, nil).
func (c *Client) GetGlobalSettings(ctx context.Context, bucket string) (*GlobalSettings, error) {
	return getResource[GlobalSettings](ctx, c, c.globalSettingsURL(bucket))
}

// SaveGlobalSettings creates or replaces the global settings.
func (c *Client) SaveGlobalSettings(ctx context.Context, bucket string, settings *GlobalSettings) error {
	return saveResource(ctx, c, c.globalSettingsURL(bucket), settings)
}

// DeleteGlobalSettings removes the global settings. A 404 is success.
func (c *Client) DeleteGlobalSettings(ctx context.Context, bucket string) error {
	return deleteResource(ctx, c, c.globalSettingsURL(bucket))
}

func (c *Client) fileGlobalSettingsURL() string {
	return c.baseURL + "/v1/admin/config/file/settings/" + globalSettingsPath
}

// GetFileGlobalSettings reads the global settings from DIAL Core's static
// configuration. The endpoint is read-only, so there is no Save or Delete. A
// 404 returns (nil, nil).
func (c *Client) GetFileGlobalSettings(ctx context.Context) (*GlobalSettings, error) {
	return getResource[GlobalSettings](ctx, c, c.fileGlobalSettingsURL())
}
