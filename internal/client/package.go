package client

import "context"

// Package mirrors DIAL Core's PolicyPackage: a named group of deployments that
// a policy references as "@<package>" in its `object`.
//
// `name` is not modelled: Core derives it from the path. GET also returns
// `status`, which is ignored. Core requires a non-empty `deployments`, keeps its
// order and keeps duplicates.
type Package struct {
	Deployments []string `json:"deployments"`
	Description *string  `json:"description,omitempty"`
}

func (c *Client) packageURL(bucket, path string) string {
	return c.baseURL + "/v1/packages/" + escapeSegment(bucket) + "/" + escapeSegment(path)
}

// GetPackage reads a package. A 404 returns (nil, nil).
func (c *Client) GetPackage(ctx context.Context, bucket, path string) (*Package, error) {
	return getResource[Package](ctx, c, c.packageURL(bucket, path))
}

// SavePackage creates or replaces a package.
func (c *Client) SavePackage(ctx context.Context, bucket, path string, pkg *Package) error {
	return saveResource(ctx, c, c.packageURL(bucket, path), pkg)
}

// DeletePackage removes a package. A 404 is success. Core answers 409 while a
// policy references the package.
func (c *Client) DeletePackage(ctx context.Context, bucket, path string) error {
	return deleteResource(ctx, c, c.packageURL(bucket, path))
}
