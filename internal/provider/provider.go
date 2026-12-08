// Copyright 2021 Rubrik, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/aws"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// Provider defines the schema and resource map for the RSC provider.
func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			shared.KeyCredentials: {
				Type:     schema.TypeString,
				Optional: true,
				Description: "The service account credentials, service account credentials file name or local user " +
					"account name to use when accessing RSC.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyTokenCache: {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Enable or disable the token cache. The token cache is enabled by default.",
			},
			shared.KeyTokenCacheDir: {
				Type:     schema.TypeString,
				Optional: true,
				Description: "The directory where cached authentication tokens are stored. The OS directory for " +
					"temporary files is used by default.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyTokenCacheSecret: {
				Type:      schema.TypeString,
				Optional:  true,
				Sensitive: true,
				Description: "The secret used as input when generating an encryption key for the authentication " +
					"token. The encryption key is derived from the RSC account information by default.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
		},

		ResourcesMap: withDeprecatedPolarisAlias(map[string]*schema.Resource{
			shared.KeyPolarisAWSAccount:                         aws.ResourceAwsAccount(),
			shared.KeyPolarisAWSArchivalLocation:                aws.ResourceAwsArchivalLocation(),
			shared.KeyPolarisAWSCloudCluster:                    aws.ResourceAwsCloudCluster(),
			shared.KeyPolarisAWSCNPAccountTrustPolicy:           aws.ResourceAwsCnpAccountTrustPolicy(),
			shared.KeyPolarisAWSExocompute:                      aws.ResourceAwsExocompute(),
			shared.KeyPolarisAWSExocomputeClusterAttachment:     aws.ResourceAwsExocomputeClusterAttachment(),
			shared.KeyPolarisAWSPrivateContainerRegistry:        aws.ResourceAwsPrivateContainerRegistry(),
			shared.KeyPolarisAzureCloudCluster:                  resourceAzureCloudCluster(),
			shared.KeyPolarisAzureSubscription:                  resourceAzureSubscription(),
			shared.KeyPolarisCDMBootstrap:                       resourceCDMBootstrap(),
			shared.KeyPolarisCDMBootstrapCCESAWS:                resourceCDMBootstrapCCESAWS(),
			shared.KeyPolarisCDMBootstrapCCESAzure:              resourceCDMBootstrapCCESAzure(),
			shared.KeyPolarisCDMRegistration:                    resourceCDMRegistration(),
			shared.KeyPolarisDataCenterAWSAccount:               resourceDataCenterAWSAccount(),
			shared.KeyPolarisDataCenterArchivalLocationAmazonS3: resourceDataCenterArchivalLocationAmazonS3(),
			shared.KeyPolarisRefresh:                            resourceRefresh(),
			shared.KeyPolarisSLADomain:                          resourceSLADomain(),
			shared.KeyPolarisSLADomainAssignment:                resourceSLADomainAssignment(),
			shared.KeyPolarisTagRule:                            resourceTagRule(),
		}),

		DataSourcesMap: withDeprecatedPolarisAlias(map[string]*schema.Resource{
			shared.KeyPolarisSLADomain: dataSourceSLADomain(),
			shared.KeyPolarisTagRule:   dataSourceTagRule(),
		}),

		ConfigureContextFunc: providerConfigure,
	}
}

// providerConfigure configures the RSC provider.
func providerConfigure(ctx context.Context, d *schema.ResourceData) (any, diag.Diagnostics) {
	cacheParams := polaris.CacheParams{
		Enable: d.Get(shared.KeyTokenCache).(bool),
		Dir:    d.Get(shared.KeyTokenCacheDir).(string),
		Secret: d.Get(shared.KeyTokenCacheSecret).(string),
	}

	client, err := shared.NewClient(ctx, d.Get("credentials").(string), cacheParams)
	if err != nil {
		return nil, diag.FromErr(err)
	}

	return client, nil
}

// withDeprecatedPolarisAlias creates a new resource map where each polaris
// keyed resource is registered under the rubrik prefix, and a deprecated
// copy is added under the original polaris key.
func withDeprecatedPolarisAlias(m map[string]*schema.Resource) map[string]*schema.Resource {
	resources := make(map[string]*schema.Resource, len(m)*2)

	for pk, res := range m {
		rk := strings.Replace(pk, "polaris_", "rubrik_", 1)
		resources[rk] = res

		depRes := *res
		depRes.DeprecationMessage = "use `" + rk + "` instead."
		resources[pk] = &depRes
	}

	return resources
}
