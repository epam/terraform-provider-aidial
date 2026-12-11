package provider

import (
	"context"
	"fmt"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &packageDataSource{}

// packageDataSource reads an API-managed package by bucket and path.
type packageDataSource struct{ client *client.Client }

func (d *packageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_package"
}

func (d *packageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a DIAL Core package (`GET /v1/packages/{bucket}/{path}`) without managing it. " + packagePreviewNote,
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, Description: "Identifier in the form <bucket>/<path>."},
			"bucket":      schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(platformBucket)}, Description: "DIAL bucket. Must be \"platform\"."},
			"path":        schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}, Description: "Package name inside the bucket."},
			"deployments": schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Names of the deployments in the package."},
			"description": schema.StringAttribute{Computed: true, Description: "Free-form description."},
			"reference":   schema.StringAttribute{Computed: true, Description: "How a policy refers to the package: `@<path>`."},
		},
	}
}

func (d *packageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *packageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state packageModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, p := state.Bucket.ValueString(), state.Path.ValueString()
	api, err := d.client.GetPackage(ctx, bucket, p)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read package", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError("Package not found", fmt.Sprintf("No package exists at bucket %q, path %q.", bucket, p))
		return
	}
	if err := setPackageState(ctx, &state, api); err != nil {
		resp.Diagnostics.AddError("Failed to read package", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
