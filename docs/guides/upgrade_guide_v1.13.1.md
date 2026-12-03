---
page_title: "Upgrade Guide: v1.13.1"
---

# Upgrade Guide v1.13.1

## Before Upgrading

Review the [changelog](changelog.md) to understand what has changed and what might cause an issue when upgrading the
provider.

~> **Note:** If you are upgrading across multiple minor versions, review the upgrade guide for each intermediate version
as well. Each guide documents breaking changes and migration steps specific to that release.

## How to Upgrade

### If you are already using the `rubrikinc/rubrik` provider

Make sure that the `version` field is configured in a way which allows Terraform to upgrade to the v1.13.1 release. One
way of doing this is by using the pessimistic constraint operator `~>`, which allows Terraform to upgrade to the latest
release within the same minor version:
```terraform
terraform {
  required_providers {
    rubrik = {
      source  = "rubrikinc/rubrik"
      version = "~> 1.13.1"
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
      version = "~> 1.13.1"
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
      version = "~> 1.13.1"
    }
  }
}
```
If your configuration contains an explicit `provider "polaris" {}` block, rename it to `provider "rubrik" {}`.

The following resources support state migration via Terraform's `moved` block:

* `polaris_aws_account_managed` → `rubrik_aws_account_managed`
* `polaris_aws_account_managed_stack` → `rubrik_aws_account_managed_stack`
* `polaris_aws_cnp_account` → `rubrik_aws_cnp_account`
* `polaris_aws_cnp_account_attachments` → `rubrik_aws_cnp_account_attachments`
* `polaris_aws_custom_tags` → `rubrik_aws_custom_tags`
* `polaris_azure_archival_location` → `rubrik_azure_archival_location`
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

### RCV archival location data sources

The new `rubrik_aws_rcv_archival_location`, `rubrik_azure_rcv_archival_location` and
`rubrik_gcp_rcv_archival_location` data sources look up a Rubrik Cloud Vault (RCV) archival location by ID or by name:
```terraform
data "rubrik_aws_rcv_archival_location" "by_id" {
  id = "db34f042-79ea-48b1-bab8-c40dfbf2ab82"
}

data "rubrik_aws_rcv_archival_location" "by_name" {
  name = "my-rcv-archival-location"
}
```
Besides `id` and `name`, they return the region, storage tier, connection status, location template and encryption
type of the archival location, and the key manager key when the archival location is encrypted with one. The data
sources are also available as `polaris_aws_rcv_archival_location`, `polaris_azure_rcv_archival_location` and
`polaris_gcp_rcv_archival_location`.

See the [rubrik_aws_rcv_archival_location](../data-sources/aws_rcv_archival_location.md),
[rubrik_azure_rcv_archival_location](../data-sources/azure_rcv_archival_location.md) and
[rubrik_gcp_rcv_archival_location](../data-sources/gcp_rcv_archival_location.md) documentation for all attributes.

## Significant Changes

### The archival location data sources only find customer hosted archival locations

Since v1.12.0, the `rubrik_aws_archival_location`, `rubrik_azure_archival_location` and
`rubrik_gcp_archival_location` data sources only find customer hosted archival locations. Before v1.12.0 they also
matched an RCV archival location by ID or name, but only populated its `id` and `name`. Looking up an RCV archival
location with them fails with a not found error, which now names the RCV data source to use.

To look up an RCV archival location, change the data source type to the matching RCV data source and update the
references to it. For example:
```terraform
data "rubrik_aws_archival_location" "location" {
  name = "my-rcv-archival-location"
}
```
becomes:
```terraform
data "rubrik_aws_rcv_archival_location" "location" {
  name = "my-rcv-archival-location"
}
```
The `id` and `name` attributes are the same in both data sources. The other attributes differ, the RCV data sources
return attributes such as `region`, `tier` and `encryption_type` instead of the customer hosted attributes such as
`bucket_prefix` and `storage_class`.

The RCV data sources don't support the deprecated `archival_location_id` field of the `rubrik_aws_archival_location`
and `rubrik_azure_archival_location` data sources. If your configuration looks up the archival location with
`archival_location_id`, use `id` instead, and replace any references to the `archival_location_id` attribute with
`id`.

Reading an RCV archival location encrypted with a key from a key manager requires the `VIEW_KMS_KEY_VAULT` permission,
in addition to `VIEW_STORAGE_SETTINGS`. If the RCV data source reports a missing `VIEW_KMS_KEY_VAULT` permission, add
that permission to the RSC role of the service account used by the provider.
