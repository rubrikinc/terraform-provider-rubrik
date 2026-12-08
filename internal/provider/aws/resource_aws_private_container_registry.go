// Copyright 2023 Rubrik, Inc.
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

package aws

import (
	"context"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/pcr"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const awsPrivateContainerRegistryDescription = `
The ´rubrik_aws_private_container_registry´ resource enables the private container
registry (PCR) feature for the RSC customer account. This disables the standard
Rubrik container registry.

~> **Note:** Even though the ´rubrik_aws_private_container_registry´ resource ID
   is an RSC cloud account ID, there can only be a single PCR per RSC customer
   account.

## Exocompute Image Bundles
The following GraphQL query can be used to retrieve information about the image
bundles used by RSC for exocompute:
´´´graphql
query ExotaskImageBundle($input: GetExotaskImageBundleInput) {
  exotaskImageBundle(input: $input) {
    bundleImages {
      name
      sha
      tag
    }
    bundleVersion
    eksVersion
    repoUrl
  }
}
´´´
The ´repoUrl´ field holds the URL to the RSC container registry from where the RSC
images can be pulled.

The input is an object with the following structure:
´´´json
{
  "input": {
    "eksVersion": "1.29"
  }
}
´´´
Where ´eksVersion´ is the version of the customer's' EKS cluster. ´eksVersion´ is
optional, if it's not specified it defaults to the latest EKS version supported by
RSC.

The following GraphQL mutation can be used to set the approved bundle version for
the RSC customer account:
´´´graphql
mutation SetBundleApprovalStatus($input: SetBundleApprovalStatusInput!) {
  setBundleApprovalStatus(input: $input)
}
´´´
The input is an object with the following structure:
´´´json
{
  "input": {
    "approvalStatus": "ACCEPTED",
    "bundleVersion": "1.164",
    "bundleMetadata": {
      "eksVersion": "1.29"
    }
  }
}
´´´
Where ´approvalStatus´ can be either ´ACCEPTED´ or ´REJECTED´. ´bundleVersion´ is
the the bundle version being approved or rejected. ´eksVersion´ is the version
of the customer's EKS cluster.
`

func ResourceAwsPrivateContainerRegistry() *schema.Resource {
	return &schema.Resource{
		CreateContext: awsCreatePrivateContainerRegistry,
		ReadContext:   awsReadPrivateContainerRegistry,
		UpdateContext: awsUpdatePrivateContainerRegistry,
		DeleteContext: awsDeletePrivateContainerRegistry,

		Description: shared.Description(awsPrivateContainerRegistryDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "RSC cloud account ID (UUID).",
			},
			shared.KeyAccountID: {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
				Description: "RSC cloud account ID (UUID) of the AWS account hosting the Exocompute. Changing this " +
					"forces a new resource to be created.",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeyNativeID: {
				Type:     schema.TypeString,
				Required: true,
				Description: "AWS account ID of the AWS account that will pull images from the RSC container " +
					"registry.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyURL: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "URL for customer provided private container registry.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func awsCreatePrivateContainerRegistry(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsCreatePrivateContainerRegistry")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id, err := uuid.Parse(d.Get(shared.KeyAccountID).(string))
	if err != nil {
		return diag.FromErr(err)
	}
	nativeID := d.Get(shared.KeyNativeID).(string)
	url := d.Get(shared.KeyURL).(string)
	if err := pcr.Wrap(client).SetAWSRegistry(ctx, id, nativeID, url); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(id.String())
	awsReadPrivateContainerRegistry(ctx, d, m)
	return nil
}

func awsReadPrivateContainerRegistry(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsReadPrivateContainerRegistry")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	pcrInfo, err := pcr.Wrap(client).AWSRegistry(ctx, id)
	if err != nil {
		return diag.FromErr(err)
	}
	if pcrInfo.PCRDetails.RegistryURL == "" {
		d.SetId("")
		return nil
	}

	if err := d.Set(shared.KeyAccountID, id.String()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyNativeID, pcrInfo.PCRDetails.ImagePullDetails.NativeID); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyURL, pcrInfo.PCRDetails.RegistryURL); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func awsUpdatePrivateContainerRegistry(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsUpdatePrivateContainerRegistry")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	nativeID := d.Get(shared.KeyNativeID).(string)
	url := d.Get(shared.KeyURL).(string)
	if err := pcr.Wrap(client).SetAWSRegistry(ctx, id, nativeID, url); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func awsDeletePrivateContainerRegistry(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsDeletePrivateContainerRegistry")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	if err := pcr.Wrap(client).RemoveRegistry(ctx, id); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")
	return nil
}
