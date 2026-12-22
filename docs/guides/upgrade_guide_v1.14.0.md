---
page_title: "Upgrade Guide: v1.14.0"
---

# Upgrade Guide v1.14.0

## Before Upgrading

Review the [changelog](changelog.md) to understand what has changed and what might cause an issue when upgrading the
provider.

~> **Note:** If you are upgrading across multiple minor versions, review the upgrade guide for each intermediate version
as well. Each guide documents breaking changes and migration steps specific to that release.

## How to Upgrade

### If you are already using the `rubrikinc/rubrik` provider

Make sure that the `version` field is configured in a way which allows Terraform to upgrade to the v1.14.0 release. One
way of doing this is by using the pessimistic constraint operator `~>`, which allows Terraform to upgrade to the latest
release within the same minor version:
```terraform
terraform {
  required_providers {
    rubrik = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.14.0"
    }
  }
}
```
Then upgrade the provider by running:
```shell
% terraform init -upgrade
```
Validate the configuration:
```shell
% terraform plan
```
Review [Significant Changes](#significant-changes) for configuration changes. If the plan has only refresh changes,
persist them with:
```shell
% terraform apply -refresh-only
```

### If you are coming from the `rubrikinc/polaris` provider

Choose a default prefix for each module and update any provider declarations and module `providers` mappings that refer
to the old local name. Terraform infers the local provider name from the type prefix unless the block specifies a
`provider` explicitly. Apply the upgrade separately in each workspace that uses the provider.

#### Option 1: Switch source to `rubrikinc/rubrik` but keep the `polaris` local name

This is the lowest-friction way to move to the renamed provider, and the recommended path for any module that contains
a resource which does not yet support the `moved {}` block (see Option 2 for the list of resources that do). Update
only the `source` field in `required_providers`, leaving the local provider name as `polaris`:
```terraform
terraform {
  required_providers {
    polaris = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.14.0"
    }
  }
}
```
The renamed provider still registers the `polaris_*` types, so their Terraform addresses do not change. Keep those
names in your configuration and expect deprecation warnings. No `moved` blocks or re-imports are needed. See
[Applying the upgrade](#applying-the-upgrade) for changing the provider source recorded in state.

#### Option 2: Switch source to `rubrikinc/rubrik` and change the local name to `rubrik`

Use this path to adopt the `rubrik_*` names. Changing a resource's type with a `moved` block requires Terraform v1.8.0
or later. Check that each managed resource you want to rename is listed below, or has a documented import path. Update
both the local name and the source:
```terraform
terraform {
  required_providers {
    rubrik = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.14.0"
    }
  }
}
```
If your configuration contains an explicit `provider "polaris" {}` block, rename it to `provider "rubrik" {}`.

The following resources support state migration via Terraform's `moved` block:

* `polaris_aws_account_managed` → `rubrik_aws_account_managed`
* `polaris_aws_account_managed_stack` → `rubrik_aws_account_managed_stack`
* `polaris_aws_cloud_cluster` → `rubrik_aws_cloud_cluster`
* `polaris_aws_cnp_account` → `rubrik_aws_cnp_account`
* `polaris_aws_cnp_account_attachments` → `rubrik_aws_cnp_account_attachments`
* `polaris_aws_custom_tags` → `rubrik_aws_custom_tags`
* `polaris_azure_archival_location` → `rubrik_azure_archival_location`
* `polaris_azure_cloud_cluster` → `rubrik_azure_cloud_cluster`
* `polaris_azure_custom_tags` → `rubrik_azure_custom_tags`
* `polaris_azure_devops_organization` → `rubrik_azure_devops_organization`
* `polaris_azure_exocompute` → `rubrik_azure_exocompute`
* `polaris_azure_exocompute_cluster_attachment` → `rubrik_azure_exocompute_cluster_attachment` (deprecated)
* `polaris_azure_private_container_registry` → `rubrik_azure_private_container_registry`
* `polaris_azure_service_principal` → `rubrik_azure_service_principal`
* `polaris_custom_role` → `rubrik_custom_role`
* `polaris_data_center_azure_subscription` → `rubrik_data_center_azure_subscription`
* `polaris_gcp_archival_location` → `rubrik_gcp_archival_location`
* `polaris_gcp_cloud_cluster` → `rubrik_gcp_cloud_cluster`
* `polaris_gcp_custom_labels` → `rubrik_gcp_custom_labels`
* `polaris_gcp_exocompute` → `rubrik_gcp_exocompute`
* `polaris_gcp_project` → `rubrik_gcp_project`
* `polaris_gcp_service_account` → `rubrik_gcp_service_account`
* `polaris_role_assignment` → `rubrik_role_assignment`
* `polaris_sso_group` → `rubrik_sso_group`
* `polaris_user` → `rubrik_user`

For each of these resources, rename the `resource` block to use the `rubrik` prefix and add a `moved {}` block
referencing the old and new Terraform addresses. For example, a `polaris_aws_cnp_account` resource named `account` would
become:
```terraform
moved {
  from = polaris_aws_cnp_account.account
  to   = rubrik_aws_cnp_account.account
}

resource "rubrik_aws_cnp_account" "account" {
  # ... existing configuration ...
}
```
Terraform refreshes data sources from their configuration. Rename their types and references without adding a `moved`
block. For example, a `polaris_aws_cnp_artifacts` data source named `artifacts` would become:
```terraform
data "rubrik_aws_cnp_artifacts" "artifacts" {
  # ... existing configuration ...
}
```
For a resource not on the list, prefer Option 1. If you choose to rename it anyway, verify that the destination
supports import before removing the old address from state. Without a move or an import, Terraform can plan to destroy
the existing resource and create another.

#### Applying the upgrade

In an existing workspace, check `terraform providers` for the provider addresses recorded in state. If the state still
lists `rubrikinc/polaris` and you are switching all uses of it in this workspace, back up the state and rewrite the old
address:
```shell
% terraform state replace-provider registry.terraform.io/rubrikinc/polaris registry.terraform.io/rubrikinc/rubrik
```
This command changes the provider source for the entire workspace. It does not change resource type names. Do not use
it for a partial migration that still uses `rubrikinc/polaris`.

After updating the configuration, install the renamed provider:
```shell
% terraform init -upgrade
```
Run `terraform plan` and check that the provider switch does not create, replace, or destroy managed resources. For
Option 2, check that the plan reports each intended move. Review [Significant Changes](#significant-changes) for
configuration changes, then apply the reviewed changes with `terraform apply` to save the state.

## New Features

### Automated KMS key sharing for AWS Exocompute

Opt in with `automated_key_sharing = true` on a [rubrik_aws_exocompute application mapping](../resources/aws_exocompute.md#automated-kms-key-sharing).
Leave the setting out to keep the existing mapping's sharing mode. Explicitly changing the setting replaces the mapping.

For a manually onboarded application account, attach the returned policy to the existing application role with
the AWS provider, then finalize the mapping with
[rubrik_aws_exocompute_kms_confirmation](../resources/aws_exocompute_kms_confirmation.md). For a single-account
CloudFormation setup, use the RSC-provided launch URL to approve the update in AWS. Revoke in RSC and approve
the cleanup stack update before destroying the Terraform resource. Import reads the current mode and status but
cannot recover the create-only IAM policy or launch URL.

For [gateway key support](../resources/aws_exocompute.md#gateway-keys-for-aws-managed-encryption), explicitly
set `gateway_key_creation = true`. Leave it unset for existing sharing-only configurations. Turning gateway
creation on or off for an existing mapping replaces it. For manual IAM, provide the same primary multi-Region
key ARN on the mapping and confirmation. For CloudFormation, omit the ARN and approve the stack update.

### Importing cloud clusters

The AWS, Azure, and GCP cloud cluster resources support import by cluster UUID or resource identity. Import requires the
original RSC create record. A mismatch in a recorded immutable setting plans replacement, so review the plan before applying it.

```terraform
import {
  to = rubrik_aws_cloud_cluster.cluster
  id = "bf1e49fe-7ef4-4cff-b36b-237c7ea4aab1"
}
```

For AWS and GCP, match the original CDM version rather than the installed version. Azure records the marketplace image
version instead; the first apply records the configured `cdm_version` without changing the cluster. For AWS and Azure,
if RSC did not record the VM type, explicitly set `vm_config.vm_type` to the existing type. See the
[AWS](../resources/aws_cloud_cluster.md#import), [Azure](../resources/azure_cloud_cluster.md#import), and
[GCP](../resources/gcp_cloud_cluster.md#import) resource documentation for details.

## Significant Changes

### Cloud cluster resources moved to the Plugin Framework

The AWS and Azure cloud cluster resources and their deprecated `polaris_` aliases now use the Terraform Plugin Framework.
Existing state upgrades automatically. An unchanged configuration should not replace the cluster. On Azure, prefer
omitting an empty `availability_zone` to avoid a one-time, state-only update.

If you manage an AWS cluster with `rubrikinc/polaris`, upgrade that provider to v1.12.2 before switching providers.
That release fixes how `polaris_aws_cloud_cluster` writes `cloud_account_id` to state. Check that `terraform plan` shows
no cluster changes before applying.

- `cluster_config.admin_email` must be a bare email address such as `user@example.com`, without a display name or angle brackets.
- Refresh preserves the create-time `vm_config.cdm_version` instead of replacing it with the installed version.
- Azure `vm_config.cdm_product` is computed at create; refresh no longer looks up the marketplace image.
- Create applies the `timezone` and `location` set in `cluster_config`.
- A failed DNS or NTP read on a disconnected cluster produces a warning and leaves the previous state values intact.

### Cloud cluster default timeout removed

Remove `default` from the AWS and Azure cloud cluster `timeouts` blocks. State upgrades drop that key automatically.
The `create` and `read` keys are still supported; update and delete no longer have a provider-configured timeout.

```terraform
resource "rubrik_aws_cloud_cluster" "cluster" {
  # ... existing configuration ...

  timeouts {
    create = "90m"
    read   = "20m"
  }
}
```

### The SPDX SBOM release assets are renamed

Each release archive's SPDX SBOM is now named `<archive>.zip.spdx.json` instead of `<archive>.zip.sbom.json`, for
example `terraform-provider-rubrik_1.14.0_linux_amd64.zip.spdx.json`. The contents are unchanged. Update any scripts or
pipelines that download the SBOM by name. Releases also include a CycloneDX SBOM named `<archive>.zip.cdx.json`.
