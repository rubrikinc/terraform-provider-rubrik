---
page_title: "Upgrade Guide: v1.13.0"
---

# Upgrade Guide v1.13.0

## Before Upgrading

Review the [changelog](changelog.md) to understand what has changed and what might cause an issue when upgrading the
provider.

~> **Note:** If you are upgrading across multiple minor versions, review the upgrade guide for each intermediate version
as well. Each guide documents breaking changes and migration steps specific to that release.

## How to Upgrade

### If you are already using the `rubrikinc/rubrik` provider

Make sure that the `version` field is configured in a way which allows Terraform to upgrade to the v1.13.0 release. One
way of doing this is by using the pessimistic constraint operator `~>`, which allows Terraform to upgrade to the latest
release within the same minor version:
```terraform
terraform {
  required_providers {
    rubrik = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.13.0"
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
Review [Significant Changes](#significant-changes) for expected state differences and configuration changes. Do not apply an unexpected replacement. If the plan has only refresh changes, persist them with:
```shell
% terraform apply -refresh-only
```
Use a normal `terraform apply` after reviewing any planned configuration changes. You do not need `moved` blocks for resources already named `rubrik_*`: moving a resource implementation from SDKv2 to the Plugin Framework does not change its Terraform address.

### If you are coming from the `rubrikinc/polaris` provider

Choose a default prefix for each module and update any provider declarations and module `providers` mappings that refer to the old local name. Terraform infers the local provider name from the type prefix unless the block specifies a `provider` explicitly. Apply the upgrade separately in each workspace that uses the provider.

#### Option 1: Switch source to `rubrikinc/rubrik` but keep the `polaris` local name

This is the lowest-friction way to move to the renamed provider, and the recommended path for any module that contains
a resource which does not yet support the `moved {}` block (see Option 2 for the list of resources that do). Update
only the `source` field in `required_providers`, leaving the local provider name as `polaris`:
```terraform
terraform {
  required_providers {
    polaris = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.13.0"
    }
  }
}
```
The renamed provider still registers the `polaris_*` types, so their Terraform addresses do not change. Keep those names in your configuration and expect deprecation warnings. No `moved` blocks or re-imports are needed. See [Applying the upgrade](#applying-the-upgrade) for changing the provider source recorded in state.

#### Option 2: Switch source to `rubrikinc/rubrik` and change the local name to `rubrik`

Use this path to adopt the `rubrik_*` names. Changing a resource's type with a `moved` block requires Terraform v1.8.0 or later. Check that each managed resource you want to rename is listed below, or has a documented import path. Update both the local name and the source:
```terraform
terraform {
  required_providers {
    rubrik = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.13.0"
    }
  }
}
```
If your configuration contains an explicit `provider "polaris" {}` block, rename it to `provider "rubrik" {}`.

The following resources support state migration via Terraform's `moved` block. The ten resources newly migrated to the Plugin Framework in this release are marked **New in v1.13.0**.

* `polaris_aws_account_managed` → `rubrik_aws_account_managed`
* `polaris_aws_account_managed_stack` → `rubrik_aws_account_managed_stack`
* `polaris_aws_cnp_account` → `rubrik_aws_cnp_account`
* `polaris_aws_cnp_account_attachments` → `rubrik_aws_cnp_account_attachments`
* `polaris_aws_custom_tags` → `rubrik_aws_custom_tags`
* `polaris_azure_archival_location` → `rubrik_azure_archival_location` (**New in v1.13.0**)
* `polaris_azure_custom_tags` → `rubrik_azure_custom_tags`
* `polaris_azure_devops_organization` → `rubrik_azure_devops_organization`
* `polaris_azure_exocompute` → `rubrik_azure_exocompute` (**New in v1.13.0**)
* `polaris_azure_exocompute_cluster_attachment` → `rubrik_azure_exocompute_cluster_attachment` (**New in v1.13.0**; deprecated)
* `polaris_azure_private_container_registry` → `rubrik_azure_private_container_registry` (**New in v1.13.0**)
* `polaris_azure_service_principal` → `rubrik_azure_service_principal` (**New in v1.13.0**)
* `polaris_custom_role` → `rubrik_custom_role`
* `polaris_data_center_azure_subscription` → `rubrik_data_center_azure_subscription` (**New in v1.13.0**)
* `polaris_gcp_archival_location` → `rubrik_gcp_archival_location` (**New in v1.13.0**)
* `polaris_gcp_cloud_cluster` → `rubrik_gcp_cloud_cluster`
* `polaris_gcp_custom_labels` → `rubrik_gcp_custom_labels`
* `polaris_gcp_exocompute` → `rubrik_gcp_exocompute` (**New in v1.13.0**)
* `polaris_gcp_project` → `rubrik_gcp_project` (**New in v1.13.0**)
* `polaris_gcp_service_account` → `rubrik_gcp_service_account` (**New in v1.13.0**)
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
Terraform refreshes data sources from their configuration. Rename their types and references without adding a `moved` block. For example, a `polaris_aws_cnp_artifacts` data source named `artifacts` would become:
```terraform
data "rubrik_aws_cnp_artifacts" "artifacts" {
  # ... existing configuration ...
}
```
For a resource not on the list, prefer Option 1. If you choose to rename it anyway, verify that the destination supports import before removing the old address from state. Without a move or an import, Terraform can plan to destroy the existing resource and create another.

#### Applying the upgrade

In an existing workspace, check `terraform providers` for the provider addresses recorded in state. If the state still lists `rubrikinc/polaris` and you are switching all uses of it in this workspace, back up the state and rewrite the old address:
```shell
% terraform state replace-provider registry.terraform.io/rubrikinc/polaris registry.terraform.io/rubrikinc/rubrik
```
This command changes the provider source for the entire workspace. It does not change resource type names. Do not use it for a partial migration that still uses `rubrikinc/polaris`.

After updating the configuration, install the renamed provider:
```shell
% terraform init -upgrade
```
Run `terraform plan` and check that the provider switch does not create, replace, or destroy managed resources. For Option 2, check that the plan reports each intended move. Review [Significant Changes](#significant-changes) for expected state differences, then apply the reviewed changes with `terraform apply` to save the state.

## New Features

### AWS accounts using multiple roles

RSC can onboard an AWS account using the IAM roles workflow with one IAM role per feature, instead of a single
`CROSSACCOUNT` role carrying the permissions of every feature. Which role mode an account uses is decided by RSC, and
fixed when the roles of the account are registered with the `rubrik_aws_cnp_account_attachments` resource. The
`trust_policies` field of the `rubrik_aws_cnp_account` resource always holds the trust policies of the role mode of the
account.

The `rubrik_aws_cnp_artifacts` and `rubrik_aws_cnp_permissions` data sources accept the AWS account ID in the new
`native_id` field. If omitted, RSC returns the legacy single-role artifacts and policies. If provided, RSC returns
artifacts and policies matching the account's trust policies: one role per feature in multi-role mode or a single
`CROSSACCOUNT` role in single-role mode. If the account has not been onboarded yet, RSC uses the role mode configured
for new accounts.

Pass the AWS account ID directly to both data sources as a value known at plan time, such as an input variable. This
lets Terraform read the role keys during planning and onboard the account in a single `terraform apply`:
```terraform
variable "account_id" {
  description = "AWS account ID."
  type        = string
}

locals {
  features = {
    CLOUD_DISCOVERY         = ["BASIC"]
    CLOUD_NATIVE_PROTECTION = ["BASIC"]
  }
}

data "rubrik_aws_cnp_artifacts" "artifacts" {
  native_id = var.account_id

  dynamic "feature" {
    for_each = local.features
    content {
      name              = feature.key
      permission_groups = feature.value
    }
  }
}

data "rubrik_aws_cnp_permissions" "permissions" {
  for_each  = data.rubrik_aws_cnp_artifacts.artifacts.role_keys
  native_id = var.account_id
  role_key  = each.key

  dynamic "feature" {
    for_each = local.features
    content {
      name              = feature.key
      permission_groups = feature.value
    }
  }
}

resource "rubrik_aws_cnp_account" "account" {
  name      = "My Account"
  native_id = var.account_id
  regions   = ["us-east-2"]

  dynamic "feature" {
    for_each = local.features
    content {
      name              = feature.key
      permission_groups = feature.value
    }
  }
}
```
Referencing `rubrik_aws_cnp_account.account.native_id` instead creates a dependency on the account resource. If that
resource has pending changes, Terraform can defer the data reads until apply, leaving the role keys needed by
`for_each` unknown at plan time.

An account using multiple roles has a role for every feature, so role key names are longer than with a single role. A
role name prefix built from the full role key, e.g. `"rubrik-${lower(each.key)}-"`, is longer than the 38 characters
AWS allows for `CLOUD_NATIVE_DYNAMODB_PROTECTION` and `CLOUD_NATIVE_UEM_KEY_MANAGEMENT`. Shorten the prefix, e.g.
`"${substr("rubrik-${lower(each.key)}", 0, 37)}-"`, which only truncates the role keys exceeding the limit. Role keys
within the limit keep the same prefix, so existing roles are not replaced.

Without `native_id`, the data sources behave as before. An account using multiple roles then gets trust policies for
one role per feature, but roles and policies for a single `CROSSACCOUNT` role, so the roles built from them do not
match.

### Azure management group onboarding

Use the [rubrik_azure_management_group resource](../resources/azure_management_group.md) to onboard an explicit set of subscriptions without OAuth. Enable the RSC feature flag `AZURE_CLOUDACCOUNTS_MANAGEMENT_GROUP_ENABLED` and grant the service principal registered with `rubrik_azure_service_principal` the `Contributor` and `User Access Administrator` roles on the management group. Use the [hierarchy data source](../data-sources/azure_management_group_hierarchy.md) to check eligibility, but do not drive the managed set directly from `eligible_subscription_ids`: it can shrink after onboarding. Do not manage the same subscription with both `rubrik_azure_management_group` and `rubrik_azure_subscription`.

### Azure DevOps collaboration protection

To onboard an organization for `AZURE_DEVOPS_DEVELOPER_COLLABORATION_PROTECTION`, declare it as a separate `feature` block in the [rubrik_azure_devops_organization resource](../resources/azure_devops_organization.md). It can be configured alongside repository protection. Use the same features and permission groups in the [onboarding script data source](../data-sources/azure_devops_script.md) and run the generated script before applying. Use [rubrik_azure_devops_permissions](../data-sources/azure_devops_permissions.md) to track permission changes per feature.

The `rubrik_gcp_cloud_cluster` resource also supports import by ID or identity. It requires the original RSC create
record and uses the recorded CDM version, not the currently installed version.
See the [GCP resource documentation](../resources/gcp_cloud_cluster.md#import).

## Significant Changes

### Framework migration and import

The [changelog](changelog.md#v1130) lists the migrated resources and data sources. Existing `rubrik_*` addresses and supported string import IDs are unchanged. Terraform v1.12.0 or later can also import the seven migrated resources that support import by identity. The Azure service principal, GCP service account, and deprecated Azure Exocompute cluster attachment still do not support import; use their `moved` blocks when renaming them from `polaris_*`.

### The `rubrik_azure_archival_location` data source can require the `VIEW_KMS_KEY_VAULT` permission

The `rubrik_azure_archival_location` data source now reads the key vault key used to encrypt the archival location,
returned in the new `key_vault_key` field. RSC only returns the key to a user with the `VIEW_KMS_KEY_VAULT` permission,
so reading an archival location encrypted with a key from a key manager now requires `VIEW_KMS_KEY_VAULT` in addition
to `VIEW_STORAGE_SETTINGS`. Reading any other archival location only requires `VIEW_STORAGE_SETTINGS`, as before.

If the data source reports a missing `VIEW_KMS_KEY_VAULT` permission after upgrading, add that permission to the RSC role of the service account used by the provider.

### The `rubrik_azure_archival_location` resource stores an unset `storage_account_region` as null

The `rubrik_azure_archival_location` resource stored an unset `storage_account_region`, used by a source region
archival location, as an empty string. It's now stored as null, and existing state is upgraded by the first plan or
apply after upgrading. An expression comparing the field to an empty string, e.g. `storage_account_region == ""`, is no longer true
for a source region archival location. Compare the field to `null` instead.

### The `rubrik_azure_archival_location` resource only accepts regions supported for archival locations

The `storage_account_region` field and the `region` field of the `customer_managed_key` block of the
`rubrik_azure_archival_location` resource only accept the Azure regions RSC supports for archival locations. A
configuration using any other Azure region fails validation after upgrading.

### Customer-managed Azure Exocompute is deprecated

RSC no longer supports attaching your own AKS cluster as an Azure Exocompute host. A `rubrik_azure_exocompute` configuration with `region` but neither `subnet` nor `pod_overlay_network_cidr` now produces a deprecation warning. The `rubrik_azure_exocompute_cluster_attachment` resource is also deprecated. Use a supported host or application configuration described in the [rubrik_azure_exocompute docs](../resources/azure_exocompute.md). Switching configurations can require replacement; review the plan before applying.

### The `rubrik_azure_exocompute` resource stores unset strings as null

The `rubrik_azure_exocompute` resource stored the unset `subnet` and `pod_overlay_network_cidr` fields, and the unset
`private_exocompute_dns_zone_id`, `resource_group_prefix` and `snapshot_private_access_dns_zone_id` fields of the
`optional_config` block, as empty strings. They're now stored as null, and existing state is upgraded by the first plan
or apply after upgrading. An expression comparing one of these fields to an empty string, e.g.
`pod_overlay_network_cidr == ""`, is no longer true when the field is unset. Compare the field to `null` instead.

### The `manifest` field of the `rubrik_azure_exocompute_cluster_attachment` resource is sensitive

The `manifest` field of the `rubrik_azure_exocompute_cluster_attachment` resource holds the token RSC uses to connect
the cluster, and is now marked as sensitive. Terraform no longer shows it in plans, and an output exposing it must be
marked `sensitive = true`, or Terraform reports an error.

### The `rubrik_data_center_azure_subscription` resource stores an unset `description` as null

The `rubrik_data_center_azure_subscription` resource stored an unset `description` as an empty string. It's now stored
as null, and existing state is upgraded by the first plan or apply after upgrading. An expression using the field as a
string, e.g. `length(rubrik_data_center_azure_subscription.subscription.description)`, fails when the field is unset.
Compare the field to `null` first, e.g. `description != null ? description : ""`.

### The `rubrik_data_center_azure_subscription` resource only accepts a UUID as `subscription_id`

The `subscription_id` field of the `rubrik_data_center_azure_subscription` resource must be a UUID. A configuration
using any other value fails validation after upgrading.

### The GCP archival location and Exocompute resources return null for unset values

* In `rubrik_gcp_archival_location`, an unset `region` is now null instead of an empty string, and unset `bucket_labels` is null instead of an empty map.
* In `rubrik_gcp_exocompute`, unset `host_project_id`, `region`, `subnet_name`, and `vpc_name` values in `regional_config` are now null instead of empty strings.

Update expressions that compare these values to empty strings or maps, and guard functions such as `length` against null. For example, use `rubrik_gcp_archival_location.location.bucket_labels == null ? {} : rubrik_gcp_archival_location.location.bucket_labels` if a consumer still needs an empty map.

### The `rubrik_gcp_project` resource only populates the configured feature block

With `feature` blocks, `cloud_native_protection` is empty. With the deprecated `cloud_native_protection` block, the `feature` set is empty. Update any outputs or expressions that read the unused block. With unchanged legacy configuration, a first plan may show the previously populated `feature` set being cleared; that change only updates Terraform state and does not disable features in RSC.

If you switch to `feature` blocks, include every enabled RSC feature you want to retain. Applying the change removes enabled features that are not configured, even though the plan cannot list them as removals from the old `feature` set. Review the plan warning before applying. Snapshots for removed features are kept unless `delete_snapshots_on_destroy` is `true`.

The state upgrade also converts legacy empty strings for unset fields to null. If you explicitly configure `organization_name = ""`, the first plan can show a one-time update from null to `""`; that change only updates state. If a project last refreshed with an older provider fails with a provider-not-configured error during state upgrade, try refreshing and saving its state with v1.12.0 before retrying v1.13.0. Do not remove the project from state or recreate it just to resolve this error.
