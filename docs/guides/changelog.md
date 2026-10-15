---
page_title: "Changelog"
---

# Changelog

## v1.14.0
* **Breaking Change:** The SPDX SBOM release assets are renamed from `<archive>.zip.sbom.json` to
  `<archive>.zip.spdx.json`. Update any scripts or pipelines that download them by name.
  [See the upgrade guide](upgrade_guide_v1.14.0.md#the-spdx-sbom-release-assets-are-renamed).
* **Breaking Change:** Remove `timeouts.default` from `rubrik_aws_cloud_cluster` and `rubrik_azure_cloud_cluster`.
  The `create` and `read` timeouts remain supported.
  [See the upgrade guide](upgrade_guide_v1.14.0.md#cloud-cluster-default-timeout-removed).
* New resource added for `rubrik_aws_exocompute_kms_confirmation` which confirms an AWS application account's
  automated KMS key sharing mapping after its IAM policy is attached.
  [[docs](../resources/aws_exocompute_kms_confirmation.md)]
* Add support for automated KMS key sharing in application mappings in `rubrik_aws_exocompute`.
  [See the upgrade guide](upgrade_guide_v1.14.0.md#automated-kms-key-sharing-for-aws-exocompute).
  [[docs](../resources/aws_exocompute.md)]
* Add a CycloneDX SBOM, `<archive>.zip.cdx.json`, for each release archive.
* Migrate `rubrik_aws_cloud_cluster` and `rubrik_azure_cloud_cluster` to the Terraform Plugin Framework. Both support
  moving state from their `polaris_` resource types and importing by ID or resource identity.
  [See the upgrade guide](upgrade_guide_v1.14.0.md#cloud-cluster-resources-moved-to-the-plugin-framework).
  [[AWS docs](../resources/aws_cloud_cluster.md)] [[Azure docs](../resources/azure_cloud_cluster.md)]
* Add import by ID or resource identity for `rubrik_gcp_cloud_cluster`. The provider reads the original RSC create record.
  [[docs](../resources/gcp_cloud_cluster.md)]
* Add newer cloud cluster instance types: `M7I_2XLARGE`, `M7I_4XLARGE`, `R7I_4XLARGE`, `M7A_2XLARGE`,
  `M7A_4XLARGE`, and `R7A_4XLARGE` for AWS; `STANDARD_D8S_V6`, `STANDARD_D16S_V6`, `STANDARD_E16S_V6`,
  `STANDARD_D8AS_V6`, `STANDARD_D16AS_V6`, and `STANDARD_E16AS_V6` for Azure. Availability depends on the CDM version.
* Improve AWS and Azure cloud cluster refresh. It preserves the create-time `cdm_version` and reports warnings, rather
  than failing, if DNS or NTP cannot be read. Azure `cdm_product` is computed at create instead of on each refresh.
* Fix AWS and Azure cloud clusters not applying the configured `timezone` and `location` at create.
* Add support for the AWS Glue Iceberg Protection and Amazon S3 Tables Iceberg Protection features,
  `GLUE_ICEBERG_PROTECTION` and `S3_TABLES_ICEBERG_PROTECTION`, which protect Apache Iceberg tables in the AWS Glue
  Data Catalog and in S3 table buckets. The features are enabled with the new `glue_iceberg_protection` and
  `s3_tables_iceberg_protection` blocks in the `rubrik_aws_account` resource, and are accepted by the
  `rubrik_aws_cnp_account` resource and the `rubrik_aws_cnp_artifacts`, `rubrik_aws_cnp_permissions` and
  `rubrik_aws_permission_groups` data sources. Their permission groups are `BASIC` and `RECOVERY`. Iceberg backups
  run on Exocompute in the region where the table data is stored. [[docs](../resources/aws_account.md)]
* Add support for the `GLUE_ICEBERG_TABLE_OBJECT_TYPE` and `S3_TABLES_ICEBERG_TABLE_OBJECT_TYPE` object types in the
  `rubrik_sla_domain` resource. The two object types can be combined with each other but not with other object
  types, require exactly one `backup_location`, and do not support the `archival` block, replication or
  `minute_schedule`. The new `iceberg_config` block selects which Iceberg snapshot each backup captures: the latest,
  the newest compacted or the newest tagged snapshot. The selection only applies to AWS Glue Iceberg tables.
  [[docs](../resources/sla_domain.md)]
* Add support for the Apache Iceberg object types `GlueIcebergCatalog`, `GlueIcebergDatabase`, `GlueIcebergTable`,
  `S3TablesIcebergCatalog`, `S3TablesIcebergNamespace` and `S3TablesIcebergTable` in the `rubrik_object` and
  `rubrik_objects` data sources, so SLA Domains can be assigned to Iceberg tables, databases, namespaces and catalogs
  with the `rubrik_sla_domain_assignment` resource. The new `parent_id` field scopes a lookup to the objects below an
  ancestor, and the new `region` field returns the AWS region of an Iceberg object.
  [[docs](../data-sources/object.md)]
* Add support for the `GLUE_ICEBERG_TABLE` and `S3_TABLES_ICEBERG_TABLE` workload types in the `workload` field of the
  `rubrik_sla_domain_assignment` resource. [[docs](../resources/sla_domain_assignment.md)]

## v1.13.1
* New data source added for `rubrik_aws_rcv_archival_location` which looks up an RCV AWS archival location by ID or
  name. Also available as `polaris_aws_rcv_archival_location`. [[docs](../data-sources/aws_rcv_archival_location.md)]
* New data source added for `rubrik_azure_rcv_archival_location` which looks up an RCV Azure archival location by ID or
  name. Also available as `polaris_azure_rcv_archival_location`.
  [[docs](../data-sources/azure_rcv_archival_location.md)]
* New data source added for `rubrik_gcp_rcv_archival_location` which looks up an RCV GCP archival location by ID or
  name. Also available as `polaris_gcp_rcv_archival_location`. [[docs](../data-sources/gcp_rcv_archival_location.md)]
* Update the bundled Rubrik Polaris Go SDK to
  [v1.13.1](https://github.com/rubrikinc/rubrik-polaris-sdk-for-go/releases/tag/v1.13.1).
* Improve the error reported by the `rubrik_aws_archival_location`, `rubrik_azure_archival_location` and
  `rubrik_gcp_archival_location` data sources when they are used to look up an RCV archival location. Since v1.12.0
  they only find customer hosted archival locations, and the error now names the RCV data source to use instead.
  [See the upgrade guide](upgrade_guide_v1.13.1.md#the-archival-location-data-sources-only-find-customer-hosted-archival-locations).
* Improve the documentation of the operations RSC adds to roles in the `rubrik_custom_role` resource.
  [[docs](../resources/custom_role.md)]

## v1.13.0
* **Breaking Change:** The `manifest` field of `rubrik_azure_exocompute_cluster_attachment` is now sensitive. Mark any
  output that exposes it with `sensitive = true`.
  [See the upgrade guide](upgrade_guide_v1.13.0.md#the-manifest-field-of-the-rubrik_azure_exocompute_cluster_attachment-resource-is-sensitive).
* **Breaking Change:** Some previously empty strings and maps are now null in the Azure archival location, Azure and
  GCP Exocompute, data center Azure subscription, GCP archival location, and GCP project resources. Update expressions
  that assume these values are never null.
  [See the affected fields in the upgrade guide](upgrade_guide_v1.13.0.md#significant-changes).
* **Breaking Change:** The `rubrik_gcp_project` resource now populates only the configured block: `feature` or the
  deprecated `cloud_native_protection`. Switching to `feature` blocks removes any enabled RSC feature not in the
  configuration.
  [See the upgrade guide](upgrade_guide_v1.13.0.md#the-rubrik_gcp_project-resource-only-populates-the-configured-feature-block).
* **Breaking Change:** `rubrik_azure_archival_location` now accepts only regions supported by RSC for archival
  locations in `storage_account_region` and `customer_managed_key.region`. `rubrik_data_center_azure_subscription`
  now validates that `subscription_id` is a UUID.
  [See the upgrade guide](upgrade_guide_v1.13.0.md#significant-changes).
* **Breaking Change:** Reading a key manager-encrypted Azure archival location with the
  `rubrik_azure_archival_location` data source now requires `VIEW_KMS_KEY_VAULT` in addition to
  `VIEW_STORAGE_SETTINGS`.
  [See the upgrade guide](upgrade_guide_v1.13.0.md#the-rubrik_azure_archival_location-data-source-can-require-the-view_kms_key_vault-permission).
* **Deprecated:** Customer-managed Azure Exocompute and the `rubrik_azure_exocompute_cluster_attachment` resource.
  RSC no longer supports this configuration. The `rubrik_azure_exocompute` resource warns when a configuration
  specifies `region` but neither `subnet` nor `pod_overlay_network_cidr`.
  [See the upgrade guide](upgrade_guide_v1.13.0.md#customer-managed-azure-exocompute-is-deprecated).

### New resources and features

* New resource added for `rubrik_azure_management_group` which onboards subscriptions from an Azure management group
  to RSC without OAuth. Requires the `AZURE_CLOUDACCOUNTS_MANAGEMENT_GROUP_ENABLED` feature flag and a service
  principal with the Contributor and User Access Administrator roles at the management group scope. Both management
  group types also have `polaris_*` aliases in `rubrikinc/rubrik`. [[docs](../resources/azure_management_group.md)]
* New data source added for `rubrik_azure_management_group_hierarchy` which lists the subscriptions and management
  groups under an Azure management group, and reports which subscriptions are eligible for onboarding.
  [[docs](../data-sources/azure_management_group_hierarchy.md)]
* Add support for multi-role AWS accounts to `rubrik_aws_cnp_artifacts` and `rubrik_aws_cnp_permissions` through the
  optional `native_id` field. Passing the AWS account ID returns the roles and policies that match the account's trust
  policies, or the role mode RSC uses for new accounts if it is not onboarded yet. Omitting `native_id` keeps the
  legacy single-role response. [See the upgrade guide](upgrade_guide_v1.13.0.md#aws-accounts-using-multiple-roles).
  [[artifacts docs](../data-sources/aws_cnp_artifacts.md)] [[permissions docs](../data-sources/aws_cnp_permissions.md)]
* Add support for `AZURE_DEVOPS_DEVELOPER_COLLABORATION_PROTECTION` in `rubrik_azure_devops_organization`,
  `rubrik_azure_devops_permissions`, `rubrik_azure_devops_script`, and `rubrik_azure_permission_groups`. It can be
  configured alongside repository protection. [[docs](../resources/azure_devops_organization.md)]
* Add the `key_vault_key` output to the `rubrik_azure_archival_location` data source. It identifies the key used to
  encrypt a location that uses an RSC key manager. [[docs](../data-sources/azure_archival_location.md)]
* Add the `feature` output to the `rubrik_azure_subscription` data source. It exposes each enabled feature's
  permission groups, regions, status, resource group, and user-assigned managed identity.
  [[docs](../data-sources/azure_subscription.md)]

### Terraform Plugin Framework migrations

The resources below can now move state from their `polaris_*` aliases to `rubrik_*` with a `moved` block. Existing
`rubrik_*` addresses and string import IDs stay the same. See the [v1.13.0 upgrade guide](upgrade_guide_v1.13.0.md)
for move instructions, Terraform version requirements, and changes to configuration and state.

**Resources**
* Migrate `rubrik_azure_archival_location`; adds import by identity. [[docs](../resources/azure_archival_location.md)]
* Migrate `rubrik_azure_exocompute`; adds import by identity. [[docs](../resources/azure_exocompute.md)]
* Migrate `rubrik_azure_exocompute_cluster_attachment`; adds resource identity, but not import.
  [[docs](../resources/azure_exocompute_cluster_attachment.md)]
* Migrate `rubrik_azure_private_container_registry`; adds import by identity.
  [[docs](../resources/azure_private_container_registry.md)]
* Migrate `rubrik_azure_service_principal`; import remains unsupported because RSC cannot read the service principal
  back. [[docs](../resources/azure_service_principal.md)]
* Migrate `rubrik_data_center_azure_subscription`; adds import by identity.
  [[docs](../resources/data_center_azure_subscription.md)]
* Migrate `rubrik_gcp_archival_location`; adds import by identity. [[docs](../resources/gcp_archival_location.md)]
* Migrate `rubrik_gcp_exocompute`; adds import by identity. [[docs](../resources/gcp_exocompute.md)]
* Migrate `rubrik_gcp_project`; adds import by identity. [[docs](../resources/gcp_project.md)]
* Migrate `rubrik_gcp_service_account`; import remains unsupported because RSC does not return the service account
  key. [[docs](../resources/gcp_service_account.md)]

**Data sources**
* Migrate `rubrik_account`. [[docs](../data-sources/account.md)]
* Migrate `rubrik_aws_archival_location`. [[docs](../data-sources/aws_archival_location.md)]
* Migrate `rubrik_azure_archival_location`. [[docs](../data-sources/azure_archival_location.md)]
* Migrate `rubrik_azure_permissions`. [[docs](../data-sources/azure_permissions.md)]
* Migrate `rubrik_azure_subscription`. [[docs](../data-sources/azure_subscription.md)]
* Migrate `rubrik_data_center_archival_location`. [[docs](../data-sources/data_center_archival_location.md)]
* Migrate `rubrik_data_center_aws_account`. [[docs](../data-sources/data_center_aws_account.md)]
* Migrate `rubrik_data_center_azure_subscription`. [[docs](../data-sources/data_center_azure_subscription.md)]
* Migrate `rubrik_deployment`. [[docs](../data-sources/deployment.md)]
* Migrate `rubrik_features`. It remains deprecated; use `rubrik_account` for feature and permission-group information
  instead. [[docs](../data-sources/account.md)]
* Migrate `rubrik_gcp_archival_location`. [[docs](../data-sources/gcp_archival_location.md)]
* Migrate `rubrik_gcp_permissions`; `permission_groups` is now optional and computed.
  [[docs](../data-sources/gcp_permissions.md)]
* Migrate `rubrik_gcp_project`; lookups still return the values stored in RSC. [[docs](../data-sources/gcp_project.md)]
* Migrate `rubrik_ncd_archival_location`. [[docs](../data-sources/ncd_archival_location.md)]
* Migrate `rubrik_sla_source_cluster`. [[docs](../data-sources/sla_source_cluster.md)]
* Migrate `rubrik_snapshot`; `exclude_quarantined` and `exclude_anomalous` still default to `true` when omitted.
  [[docs](../data-sources/snapshot.md)]

### Improvements and bug fixes

* Update the bundled Rubrik Polaris Go SDK to
  [v1.13.0](https://github.com/rubrikinc/rubrik-polaris-sdk-for-go/releases/tag/v1.13.0).
* Accept the `ARCHIVE` and `COLD` storage tiers in the `rubrik_azure_archival_location` resource, in addition to
  `COOL` and `HOT`. The default remains `COOL`. [[docs](../resources/azure_archival_location.md)]
* Stop requiring `VIEW_KMS_KEY_VAULT` when refreshing a `rubrik_azure_archival_location` resource that is not
  encrypted with a key from a key manager.
* Fix a bug in the `rubrik_aws_cloud_cluster` resource where saving `cloud_account_id` after creation failed and left
  the planned value in state.
* Fix a bug in the `rubrik_azure_archival_location` data source where `customer_managed_key` returned unused keys
  for a location encrypted with a key vault key.
* Fix a bug in `rubrik_azure_exocompute_cluster_attachment` where changing `token_refresh` failed because the
  provider called the AWS API instead of the Azure API.
* Fix a bug where calling RSC before the provider is configured, such as in a legacy state upgrader, could panic.
  The provider now reports an error.
* Fix a bug in `rubrik_gcp_project` where upgrading schema version 1 state read the Exocompute status instead of the
  Cloud Native Protection status and failed for a project without Exocompute.
* Fix a bug in `rubrik_gcp_project` where removing `credentials` from the configuration caused the provider to send
  an empty service account key on apply.
* Correct the `rubrik_gcp_archival_location` resource docs to describe `storage_class` as the GCP bucket storage class.
* Correct the `rubrik_gcp_service_account` resource docs: since v1.10.0 RSC has used the client email in the key as
  the default service account name, rather than the provider's `name` field.
  [[docs](../resources/gcp_service_account.md)]

## v1.12.0
* New resource added for `rubrik_aws_cloud_application` which manages an AWS Cloud Application, grouping the resources
  of one AWS account and region by tags and ARNs so that their configuration can be protected by an SLA Domain with the
  `AWS_CONFIG_OBJECT_TYPE` object type. The application ID is used as the object ID in the
  `rubrik_sla_domain_assignment` resource. The resource comes with a list resource.
  [[docs](../resources/aws_cloud_application.md)]
* New resource added for `rubrik_gcp_private_container_registry` which registers a customer-owned Google Artifact
  Registry as the private container registry for GCP Exocompute. The service account ownership token is write-only
  and requires Terraform v1.11.0 or later. [[docs](../resources/gcp_private_container_registry.md)]
* Add support for the `CLOUD_DISCOVERY` feature in the `rubrik_gcp_project` resource and the `rubrik_gcp_project` and
  `rubrik_gcp_permissions` data sources. Cloud Discovery is the read-only parent of the GCP protection features and has
  the single permission group `BASIC`. It is optional, but when enabled it must outlive the protection features, so the
  provider rejects a plan that removes it from a project that still has one, and removes it last when the project is
  destroyed. [[docs](../resources/gcp_project.md)]
* **Breaking Change:** The `status` attribute of the features in the `rubrik_gcp_project` resource and data source, and
  of the `cloud_native_protection` block in the `rubrik_gcp_project` resource, now holds the status as returned by RSC,
  e.g. `CONNECTED`, instead of a lower case value, e.g. `connected`. This matches the `rubrik_azure_subscription`
  resource. See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md).
* Add support for the Azure Postgres Flexible Server networking, the Azure SQL private DNS zone, the disk encryption
  set and the health check virtual machine name prefix to the `optional_config` block in the `rubrik_azure_exocompute`
  resource, using the new `postgres_subnet_id`, `postgres_private_dns_zone_id`, `sql_private_dns_zone_id`,
  `disk_encryption_set_id` and `health_check_vm_name_prefix` fields. The `postgres_subnet_id` and
  `postgres_private_dns_zone_id` fields must be specified together. When one of the new fields is not set, the value in
  RSC is kept, so a value configured using the RSC UI does not replace the Exocompute configuration. Changing one of
  the new fields replaces the Exocompute configuration, like the other fields in the `optional_config` block.
  [[docs](../resources/azure_exocompute.md)]
* Add support for the `ENCRYPTION` permission group for the Exocompute feature in the `rubrik_azure_subscription`
  resource and the `rubrik_azure_permission_groups` data source. The group lets RSC list the disk encryption sets in the
  subscription, and is used together with the `disk_encryption_set_id` field in the `rubrik_azure_exocompute` resource.
  [[docs](../resources/azure_subscription.md)]
* Add support for health checks in the `rubrik_aws_exocompute` and `rubrik_azure_exocompute` resources, using the new
  `trigger_health_check` field. When the field is `true`, the provider starts an RSC health check after the Exocompute
  configuration is created, or when the field is changed to `true`, and waits for the result. A health check which fails
  or doesn't finish is reported as a warning and the configuration is kept. Changing the field doesn't replace the
  configuration. The resources also get a `timeouts` block, the create and update timeouts default to 60 minutes.
  [[docs](../resources/aws_exocompute.md)] [[docs](../resources/azure_exocompute.md)]
* Fix a bug in `rubrik_azure_exocompute` where creating the resource failed when a private DNS zone was in a different
  subscription than the Exocompute VNet, or when the subnet had blocking network security group rules. RSC only
  reports these as warnings, and the RSC UI lets the user continue past them, so they no longer block creation. All
  other validation failures, such as a delegated subnet or an invalid private DNS zone, still block creation.
  [[docs](../resources/azure_exocompute.md)]
* Fix a bug in `rubrik_azure_private_container_registry` where updating the resource sent the RSC cloud account ID as
  the Azure app ID, and where the resource was read back as an AWS registry after creation.
* Fix a bug in `rubrik_aws_private_container_registry` and `rubrik_azure_private_container_registry` where a registry
  removed outside of Terraform was not detected, leaving the resource in state with empty values.
* Fix a bug in the `rubrik_gcp_archival_location` data source where reading an archival location crashed the provider
  when setting the `connection_status` and `region` fields. [[docs](../data-sources/gcp_archival_location.md)]
* New resource added for `rubrik_aws_rcv_archival_location` which creates and manages RCV AWS archival locations in
  RSC. Rubrik Cloud Vault storage is Rubrik owned, so the resource takes a region and a tier but no cloud account ID.
  Encryption defaults to an RCV managed key, with the `kms_key` block selecting client-side encryption and the
  `customer_provided_key` block selecting server-side encryption with a write-only, base64 encoded AES-256 key. The
  `kms_key` can be rotated in place, and an imported archival location can be given its `customer_provided_key` without
  being replaced. See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md).
  [[docs](../resources/aws_rcv_archival_location.md)]
* New resource added for `rubrik_azure_rcv_archival_location` which creates and manages RCV Azure archival locations
  in RSC. Azure is the only RCV cloud accepting a `source_workload_cloud`, letting an Azure hosted vault archive AWS
  or GCP workloads. A customer managed key is configured with the `key_vault_key` block or the `rsa_key` block, whose
  key is write-only. The `key_vault_key` can be rotated in place, and an imported archival location can be given its
  `rsa_key` without being replaced. See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md).
  [[docs](../resources/azure_rcv_archival_location.md)]
* New resource added for `rubrik_gcp_rcv_archival_location` which creates and manages RCV GCP archival locations in
  RSC. Encryption defaults to an RCV managed key, with the `kms_key` block selecting client-side encryption with a GCP
  Cloud KMS key, which can be rotated in place. See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md).
  [[docs](../resources/gcp_rcv_archival_location.md)]
* New resource added for `rubrik_aws_key_manager` which registers an AWS KMS key manager in RSC for an AWS account
  onboarded with the `CLOUD_NATIVE_UEM_KEY_MANAGEMENT` feature. RSC takes the credentials from the cloud account, so no
  credentials are stored. [[docs](../resources/aws_key_manager.md)]
* New resource added for `rubrik_azure_key_manager` which registers an Azure Key Vault key manager in RSC for an
  Azure subscription onboarded with the `CLOUD_NATIVE_UEM_KEY_MANAGEMENT` feature.
  [[docs](../resources/azure_key_manager.md)]
* New resource added for `rubrik_gcp_key_manager` which registers a GCP Cloud KMS key manager in RSC for a GCP
  project onboarded with the `CLOUD_NATIVE_UEM_KEY_MANAGEMENT` feature.
  [[docs](../resources/gcp_key_manager.md)]
* New data source added for `rubrik_aws_key_manager` which looks up a single AWS KMS key manager in RSC by name or
  by ID. The key manager ID is generated by RSC and is required, alongside a key ID from AWS, to encrypt an archival
  location with a customer managed key. [[docs](../data-sources/aws_key_manager.md)]
* New data source added for `rubrik_azure_key_manager` which looks up a single Azure Key Vault key manager in RSC
  by name or by ID. The key manager ID is generated by RSC and is required, alongside a key name and version from
  Azure, to encrypt an archival location with a customer managed key.
  [[docs](../data-sources/azure_key_manager.md)]
* New data source added for `rubrik_gcp_key_manager` which looks up a single GCP Cloud KMS key manager in RSC by
  name or by ID. The key manager ID is generated by RSC and is required, alongside a crypto key name and version from
  GCP, to encrypt an archival location with a customer managed key. [[docs](../data-sources/gcp_key_manager.md)]
* Add Terraform search support for the RCV archival location resources. Enables `terraform query` to discover RCV
  archival locations in RSC, including those not managed by Terraform.
  [[docs](../list-resources/aws_rcv_archival_location.md)]
* Add support for client-side encryption with a KMS key in the `rubrik_aws_archival_location` resource, using the new
  `kms_key` block. The key is identified by an RSC key manager ID and a key ID, and conflicts with `kms_master_key`.
  Changing the key ID rekeys the archival location in place. See the
  [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md). [[docs](../resources/aws_archival_location.md)]
* Add support for client-side encryption with a Key Vault key in the `rubrik_azure_archival_location` resource, using
  the new `key_vault_key` block. The key is identified by an RSC key manager ID, a key name and a key version, and
  conflicts with `customer_managed_key`. Changing the key name or key version rekeys the archival location in place.
  See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md). [[docs](../resources/azure_archival_location.md)]
* Add support for client-side encryption with a Cloud KMS key in the `rubrik_gcp_archival_location` resource, using
  the new `kms_key` block. The key is identified by an RSC key manager ID, a crypto key name and a key version, and
  conflicts with `customer_managed_key`. Changing the key name or key version rekeys the archival location in place.
  See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md). [[docs](../resources/gcp_archival_location.md)]
* Add support for the `CLOUD_NATIVE_UEM_KEY_MANAGEMENT` feature in the `rubrik_aws_account`,
  `rubrik_aws_cnp_account`, `rubrik_aws_cnp_account_attachments`, `rubrik_azure_subscription` and `rubrik_gcp_project`
  resources and the `rubrik_aws_cnp_artifacts`, `rubrik_aws_cnp_permissions`, `rubrik_azure_permissions` and
  `rubrik_gcp_permissions` data sources. The feature is required to register a cloud account's key management service
  as a key manager in RSC. Its permission group is `BASIC`. In the `rubrik_aws_account` and `rubrik_azure_subscription`
  resources, the feature is enabled with the `cloud_native_uem_key_management` block. See the
  [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md). [[docs](../resources/aws_cnp_account.md)]
* Improve the validation of the `rubrik_aws_cnp_account` and `rubrik_gcp_project` resources and the
  `rubrik_aws_cnp_artifacts`, `rubrik_aws_cnp_permissions`, `rubrik_azure_permissions` and `rubrik_gcp_permissions` data
  sources. Permission groups which aren't supported by the feature they are given for are now rejected when the
  configuration is planned. See the [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md).
* Improve the validation of the `kms_master_key` field in the `rubrik_aws_archival_location` resource. The field no
  longer has a schema default of `aws/s3`. A source region archival location created without a key still uses
  `aws/s3`, the same default as the RSC UI, but a specific region archival location now requires `kms_master_key` or
  `kms_key` when the configuration is planned, since RSC requires a customer managed key for a specific region. See the
  [v1.12.0 upgrade guide](upgrade_guide_v1.12.0.md). [[docs](../resources/aws_archival_location.md)]
* Fix a bug in `rubrik_azure_cloud_cluster` where reading the resource failed with an internal error from
  `azureCcCdmVersions` when RSC reported the cluster region in a different format than the native Azure region name,
  e.g. `GermanyWestCentral` instead of `germanywestcentral`. This caused `terraform plan` to fail during refresh. The
  region is now matched case-insensitively, and the `region` field of the `vm_config` block is used if the region
  reported by RSC still can't be parsed. [[docs](../resources/azure_cloud_cluster.md)]

## v1.11.2
* Update the Go version used to build the provider to 1.26.10.

## v1.11.1
* Remove the deprecation of `cluster_security_group_id` and `node_security_group_id` in the `rubrik_aws_exocompute`
  resource. RSC will continue to support security groups passed in by users, so the fields no longer produce a
  deprecation warning and do not need to be removed from the configuration. [[docs](../resources/aws_exocompute.md)]

## v1.11.0
* Add support for the Cloud Applications feature, `CLOUD_NATIVE_CONFIG_PROTECTION`, which protects the AWS
  configuration surrounding an application, such as VPC and networking, IAM, KMS and load balancers. The feature is
  enabled with the new `cloud_native_config_protection` block in the `rubrik_aws_account` resource, and is accepted
  by the `rubrik_aws_cnp_account` resource and the `rubrik_aws_cnp_artifacts` and `rubrik_aws_cnp_permissions` data
  sources. Its permission groups are `BASIC`, `BASIC_2`, `RECOVERY`, `RECOVERY_2`, `RECOVERY_3` and `RECOVERY_4`.
  [[docs](../resources/aws_account.md)]
* Add support for the `AWS_CONFIG_OBJECT_TYPE` object type in the `rubrik_sla_domain` resource, so an SLA Domain can
  protect the configuration captured by the Cloud Applications feature. The object type cannot be combined with other
  object types, cannot use a minute schedule, requires an hourly frequency of at least 6 hours, and accepts an optional
  single `backup_location`. [[docs](../resources/sla_domain.md)]
* Add support for specifying the Shared VPC host project and the GKE pods secondary IP range in the
  `regional_config` block of the `rubrik_gcp_exocompute` resource, using the new `host_project_id` and
  `secondary_range_name` fields. [[docs](../resources/gcp_exocompute.md)]
* Add support for the `GCP_BIGQUERY_PROTECTION` and `GCP_BIGQUERY_RESERVATION` features in the `rubrik_gcp_project`
  resource. `GCP_BIGQUERY_PROTECTION` enables backup and restore of BigQuery datasets in the project.
  `GCP_BIGQUERY_RESERVATION` designates the project where RSC creates the BigQuery slot reservation it runs BigQuery
  backup and recovery jobs on. Only one project per RSC account can have the reservation feature. BigQuery protection
  must be enabled for the RSC account. [[docs](../resources/gcp_project.md)]
* Add support for the `GCP_BIGQUERY_PROTECTION` and `GCP_BIGQUERY_RESERVATION` features in the
  `rubrik_gcp_permissions` data source. `GCP_BIGQUERY_PROTECTION` has the `BASIC` and `EXPORT_AND_RESTORE` permission
  groups, and `GCP_BIGQUERY_RESERVATION` has the `BASIC` permission group.
  [[docs](../data-sources/gcp_permissions.md)]
* Add support for the `GCP_BIGQUERY_OBJECT_TYPE` object type in the `rubrik_sla_domain` resource, which is used to
  protect BigQuery datasets. The object type cannot be combined with other object types, requires a
  `backup_location`, and does not support the `archival` block, replication or a minute schedule. The most frequent
  schedule must take a snapshot at least every 7 days. These rules are checked during plan.
  [[docs](../resources/sla_domain.md)]
* Fix a bug in the `rubrik_aws_permission_groups` and `rubrik_azure_permission_groups` data sources where permission
  groups not supported by the provider were returned, which failed validation when the result was passed to the account
  resources. Only permission groups supported by the provider are now returned. See the
  [v1.11.0 upgrade guide](upgrade_guide_v1.11.0.md). [[docs](../data-sources/aws_permission_groups.md)]

## v1.10.0
* **Breaking Change:** The `timeouts` block in the `rubrik_object` data source is now a nested attribute, so a custom
  read timeout is written as `timeouts = { read = "10m" }` instead of `timeouts { read = "10m" }`. This is a result of
  migrating the data source to the Terraform Plugin Framework. See the
  [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md). [[docs](../data-sources/object.md)]
* **Breaking Change:** The `rubrik_object` data source now rejects the `subscription_id`, `org_id` and `project_id`
  fields at plan time when they are set for an `object_type` they do not apply to. Previously these fields were
  silently ignored for other object types. See the [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md).
  [[docs](../data-sources/object.md)]
* **Breaking Change:** The import ID of the `rubrik_aws_custom_tags`, `rubrik_azure_custom_tags` and
  `rubrik_gcp_custom_labels` resources now identifies the scope to import, instead of being ignored. Pass the cloud
  account ID to import a resource scoped to a single cloud account, or `global` for the scope covering all cloud
  accounts of the cloud vendor. Any other import ID, including the dummy ID previously documented, is rejected. See
  the [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md).
* **Breaking Change:** The `rubrik_sla_domain` resource now rejects `backup_location` when it is set for an object
  type which does not support one, failing the apply with an error. Previously the block was sent as an AWS S3
  configuration for any object type, where RSC ignored it. See the [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md).
  [[docs](../resources/sla_domain.md)]
* **Deprecated:** `cluster_security_group_id` and `node_security_group_id` in the `rubrik_aws_exocompute`
  resource. RSC now always creates and manages the Exocompute security groups for RSC managed configurations.
  Existing configurations continue to work, but the fields will be removed in a future release. See the
  [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md). [[docs](../resources/aws_exocompute.md)]
* New `rubrik_data_security_policy` resource added which creates and manages data security policies in RSC. A
  policy matches on object conditions, in the `object_filter` block, and identity conditions, in the
  `identity_filter` block, with an optional `threshold_filter` block deciding how many matches raise a violation.
  The blocks mirror the RSC data security policy editor, which is the only filter shape RSC accepts.
  [[docs](../resources/data_security_policy.md)]
* New data source added for `rubrik_data_security_policy` which looks up a data security policy in RSC by name or by
  policy ID. [[docs](../data-sources/data_security_policy.md)]
* New resource added for `rubrik_self_serve_rolling_upgrade` which manages the account-wide self-serve rolling upgrade
  setting in RSC. [[docs](../resources/self_serve_rolling_upgrade.md)]
* New resource added for `rubrik_azure_sql_managed_instance_credentials` which configures the credentials RSC uses to
  back up an Azure SQL Managed Instance server. By default RSC connects to the managed instance using the
  `sql_credentials` block and creates the user it backs up as. Set `setup_script_installed` to `true` when the setup
  script has already created that user, in which case RSC only records which credentials to use, and authenticates
  using Microsoft Entra ID when the managed instance supports it. The credentials are write-only, so they never reach
  Terraform state, change `sql_credential_version` to send them again.
  [[docs](../resources/azure_sql_managed_instance_credentials.md)]
* Add support for the `CloudNativeTagRule` object type in the `rubrik_object` data source, resolving a cloud native
  tag rule to its RSC ID by name for use with the `rubrik_sla_domain_assignment` resource.
  [[docs](../data-sources/object.md)]
* Add support for the `AzureSqlManagedInstanceServer` object type in the `rubrik_object` data source, resolving an
  Azure SQL Managed Instance server to its RSC ID by name for use with the `rubrik_sla_domain_assignment` resource.
  Set `subscription_id` to disambiguate a server name shared across subscriptions.
  [[docs](../data-sources/object.md)]
* Add an `auth_type` attribute to the `rubrik_object` data source, reporting the authentication mechanisms an
  `AzureSqlManagedInstanceServer` supports. It decides which credentials the
  `rubrik_azure_sql_managed_instance_credentials` resource requires, and is null for all other object types.
  [[docs](../data-sources/object.md)]
* No longer require `subscription_id` when `object_type` is `AzureNativeResourceGroup` in the `rubrik_object` data
  source. Set it only to disambiguate a resource group name shared across subscriptions.
  [[docs](../data-sources/object.md)]
* Add support for the `AZURE_POSTGRES_FLEXIBLE_SERVER_PROTECTION` feature in the `rubrik_azure_permissions` data
  source, which backs up Azure Database for PostgreSQL flexible servers. The feature has the `BASIC` and `RECOVERY`
  permission groups. [[docs](../data-sources/azure_permissions.md)]
* Add support for the `postgres_flexible_server_protection` feature in the `rubrik_azure_subscription` resource,
  which enables backup and recovery of Azure Database for PostgreSQL flexible servers. Unlike the other features,
  RSC requires both an Azure resource group and a user-assigned managed identity, and the identity must be in the
  feature's resource group, so those fields are mandatory.
  [[docs](../resources/azure_subscription.md#nested-schema-for-postgres_flexible_server_protection)]
* Add support for the `AzurePostgresFlexibleServer` object type in the `rubrik_object` data source, resolving an
  Azure Postgres flexible server to its RSC ID by name for use with the `rubrik_sla_domain_assignment` resource.
  Set `subscription_id` to disambiguate a server name shared across subscriptions.
  [[docs](../data-sources/object.md)]
* Add support for the `AZURE_POSTGRES_FLEXIBLE_SERVER_OBJECT_TYPE` object type and the
  `azure_postgres_flexible_server_config` block in the `rubrik_sla_domain` resource, allowing an SLA Domain to
  protect Azure Postgres flexible servers and to set the point-in-time restore retention RSC enforces on the source
  server. The object type cannot be combined with other object types and requires a `backup_location`.
  [[docs](../resources/sla_domain.md#nested-schema-for-azure_postgres_flexible_server_config)]
* Add support for the `CLOUD_SQL_PROTECTION` feature in the `rubrik_gcp_permissions` data source, which backs up
  Google Cloud SQL instances. The feature has the `BASIC` and `EXPORT_AND_RESTORE` permission groups.
  [[docs](../data-sources/gcp_permissions.md)]
* Add support for the `CLOUD_SQL_PROTECTION` feature in the `rubrik_gcp_project` resource, which enables backup and
  in-place restore of Google Cloud SQL instances. Note, RSC runs Cloud SQL archival and archived recovery on
  Exocompute, which additionally requires the `CLOUDSQL` permission group on the `EXOCOMPUTE` feature.
  [[docs](../resources/gcp_project.md)]
* Add support for the `CLOUDSQL` permission group of the `EXOCOMPUTE` and `GCP_SHARED_VPC_HOST` features in the
  `rubrik_gcp_permissions` data source. The permission group grants the Private Service Access networking
  permissions and the temporary Cloud SQL instance permissions RSC uses for Cloud SQL archival and archived
  recovery. [[docs](../data-sources/gcp_permissions.md)]
* Add support for the `CLOUDSQL` permission group of the `EXOCOMPUTE` and `GCP_SHARED_VPC_HOST` features in the
  `rubrik_gcp_project` resource. Adding the permission group to the `EXOCOMPUTE` feature allows RSC to run Cloud
  SQL archival and archived recovery on Exocompute. Add it to the `GCP_SHARED_VPC_HOST` feature of the host
  project as well when Exocompute uses a VPC network in a shared VPC host project. Cloud SQL protection must be
  enabled for the RSC account, otherwise RSC rejects the permission group.
  [[docs](../resources/gcp_project.md)]
* Add support for the `EXPORT` and `RECOVERY` permission groups in the `CLOUD_NATIVE_S3_PROTECTION` feature in the
  `rubrik_aws_account` and `rubrik_aws_cnp_account` resources, and in the `rubrik_aws_cnp_artifacts` and
  `rubrik_aws_cnp_permissions` data sources. `RECOVERY` grants the AWS permissions required to write objects back
  into an existing bucket, and `EXPORT` the permissions required to export an S3 recovery to a newly created target
  bucket. Both require S3 recovery to be enabled for the RSC account.
  [[docs](../resources/aws_cnp_account.md)]
* Fix a bug in the `rubrik_sla_domain` resource where an SLA Domain using the
  `AZURE_POSTGRES_FLEXIBLE_SERVER_OBJECT_TYPE` object type could not be created or updated unless the AWS S3 multiple
  backup locations feature was enabled for the RSC account. The `backup_location` was not passed on, failing with an
  error stating that a `backup_location` is required. [[docs](../resources/sla_domain.md)]
* Fix a bug in the `rubrik_sla_domain` resource where a V2 (Rubrik-managed) Azure SQL Database or Azure SQL Managed
  Instance SLA Domain would additionally send its `backup_location` as an AWS S3 configuration when the AWS S3
  multiple backup locations feature was not enabled for the RSC account. [[docs](../resources/sla_domain.md)]
* Improve how features are tracked in the `rubrik_aws_cnp_account` resource. RSC enables the `CLOUD_COST_REPORT`
  feature on its own for accounts carrying a workload feature which accrues AWS spend, regardless of the feature set
  passed when onboarding. As the feature cannot be declared in the `feature` block, it showed up as a diff removing
  it, which silently disabled cost reporting for the account and came back the next time the features were onboarded.
  Only the features which can be declared are tracked now, on import as well. The same applies to the `features`
  field of the `rubrik_aws_cnp_account_attachments` resource and to the configuration generated by the
  `rubrik_aws_cnp_account` list resource. [[docs](../resources/aws_cnp_account.md)]
* Improve how an account is removed by the `rubrik_aws_cnp_account` resource. RSC removes an account once its last
  feature is removed, and it does not remove the `CLOUD_COST_REPORT` feature it enables on its own along with the
  features it was enabled for, so cost reporting is now removed explicitly. Previously the account could remain in
  RSC after the resource was destroyed. [[docs](../resources/aws_cnp_account.md)]
* Add support for excluding tags from snapshots in the `rubrik_aws_custom_tags` and `rubrik_azure_custom_tags`
  resources, and labels in the `rubrik_gcp_custom_labels` resource, through the new `excluded_tags` and
  `excluded_labels` fields. A pattern is either an exact key or a prefix wildcard, such as `temp-*`. As with custom
  tags, a resource only manages the patterns listed in its own configuration and leaves any other patterns in RSC
  untouched. See the [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md).
* The `custom_tags` field in the `rubrik_aws_custom_tags` and `rubrik_azure_custom_tags` resources, and the
  `custom_labels` field in the `rubrik_gcp_custom_labels` resource, are now optional, allowing a resource to manage
  only excluded tags. When specified, the fields must contain at least one tag or label, as must the `excluded_tags`
  and `excluded_labels` fields. At least one of the two fields must be specified.
* Add support for scoping custom tags and excluded tags to a single cloud account in the `rubrik_aws_custom_tags`,
  `rubrik_azure_custom_tags` and `rubrik_gcp_custom_labels` resources, through the new `cloud_account_id` field. When
  omitted, the tags and labels apply to all cloud accounts of the cloud vendor, as before. RSC keeps the two scopes as
  independent configurations. See the [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md).
* The `rubrik_azure_subscription` resource now reads back the name and the principal ID of the user-assigned managed
  identity of the `postgres_flexible_server_protection` feature. Previously the identity was not read back at all,
  leaving both fields empty in state after an import. Note, RSC does not return the region or the resource group name
  of an identity, so those two fields are still not read back. [[docs](../resources/azure_subscription.md)]
* Migrate the `rubrik_aws_custom_tags` resource to the Terraform Plugin Framework.
* Migrate the `rubrik_azure_custom_tags` resource to the Terraform Plugin Framework.
* Migrate the `rubrik_gcp_custom_labels` resource to the Terraform Plugin Framework.
* Add `moved {}` block support to the `rubrik_aws_custom_tags`, `rubrik_azure_custom_tags` and
  `rubrik_gcp_custom_labels` resources. This enables in-place migration from the deprecated `polaris` prefixed
  resource types to the `rubrik` prefixed resource types via a Terraform `moved {}` block, without removing the
  resources from state and re-importing them. See the [v1.10.0 upgrade guide](upgrade_guide_v1.10.0.md) for migration
  instructions.

## v1.9.1
* New resource added for `rubrik_azure_devops_organization` which onboards an Azure DevOps organization to RSC
  using a customer-supplied application (non-OAuth). [[docs](../resources/azure_devops_organization.md)]
* New data source added for `rubrik_azure_devops_script` which generates the Azure DevOps onboarding scripts to run
  against an organization out of band. [[docs](../data-sources/azure_devops_script.md)]
* New data source added for `rubrik_azure_devops_organization` which reads an onboarded Azure DevOps organization.
  [[docs](../data-sources/azure_devops_organization.md)]
* New data source added for `rubrik_azure_devops_project` which reads an Azure DevOps project.
  [[docs](../data-sources/azure_devops_project.md)]
* New data source added for `rubrik_azure_devops_repository` which reads an Azure DevOps repository.
  [[docs](../data-sources/azure_devops_repository.md)]
* New data source added for `rubrik_azure_devops_permissions` which returns the permissions RSC requires for an
  Azure DevOps feature and its permission groups, along with the version of each permission group.
  [[docs](../data-sources/azure_devops_permissions.md)]
* New list resource added for `rubrik_azure_devops_organization` which lists onboarded Azure DevOps organizations
  for discovery and bulk import. [[docs](../list-resources/azure_devops_organization.md)]
* Add `moved {}` block support to the `rubrik_azure_devops_organization` resource. This enables in-place migration
  from the deprecated `polaris` prefixed resource type to the `rubrik` prefixed resource type via a Terraform
  `moved {}` block, without offboarding the organization from RSC and re-onboarding it. See the
  [v1.9.1 upgrade guide](upgrade_guide_v1.9.1.md) for migration instructions.
* Add support for `use_case` in the `rubrik_azure_service_principal` resource, selecting whether the service
  principal is registered for cloud native protection (default) or Azure DevOps. The credentials are stored
  separately per use case. [[docs](../resources/azure_service_principal.md)]
* Add support for the `AzureDevOpsOrganization`, `AzureDevOpsProject` and `AzureDevOpsRepository` object types in
  the `rubrik_object` data source, resolving an Azure DevOps object to its RSC ID by name for use with the
  `rubrik_sla_domain_assignment` resource. [[docs](../data-sources/object.md)]
* New resource added for `rubrik_gcp_cloud_cluster` which creates a Rubrik Cloud Data Management (CDM) cluster
  with elastic storage (CCES) in GCP using RSC, including Multi-AZ resiliency via the `az_resilient` attribute and
  `subnet_az_config` blocks. The target GCP project must be onboarded to RSC with the `SERVERS_AND_APPS` feature
  enabled. The `admin_email` and `admin_password` fields are write-only, which requires Terraform v1.11.0 or later.
  State can be moved from the `polaris_gcp_cloud_cluster` resource with a `moved` block.
  [[docs](../resources/gcp_cloud_cluster.md)]
* New data source added for `rubrik_gcp_regions` which returns the GCP regions and their availability zones
  RSC supports for a cloud account, for use with the `rubrik_gcp_cloud_cluster` resource.
  [[docs](../data-sources/gcp_regions.md)]
* New data source added for `rubrik_github_organization` which reads an onboarded GitHub organization.
  [[docs](../data-sources/github_organization.md)]
* New data source added for `rubrik_github_repository` which reads a GitHub repository.
  [[docs](../data-sources/github_repository.md)]
* Add support for the `GitHubOrganization` and `GitHubRepository` object types in the `rubrik_object` data source,
  resolving a GitHub object to its RSC ID by name for use with the `rubrik_sla_domain_assignment` resource.
  [[docs](../data-sources/object.md)]
* Add support for the `GITHUB_OBJECT_TYPE` object type in the `rubrik_sla_domain` resource, allowing GitHub objects
  to be protected by an SLA Domain. [[docs](../resources/sla_domain.md)]
* Add support for looking up the `rubrik_azure_devops_organization` data source by `name`, in addition to `id` and
  `native_id`. [[docs](../data-sources/azure_devops_organization.md)]
* Refresh the documentation templates for the `rubrik_aws_cloud_cluster`, `rubrik_azure_cloud_cluster`,
  `rubrik_gcp_cloud_cluster`, `rubrik_aws_exocompute`, `rubrik_cdm_bootstrap`,
  `rubrik_cdm_bootstrap_cces_aws`, `rubrik_aws_cnp_account_trust_policy` and `rubrik_sla_domain` resources,
  and the `rubrik_azure_archival_location` and `rubrik_sla_domain` data sources, so that the published
  documentation matches the current schema. These templates hold their schema documentation inline, so it
  does not update automatically. Notably, `admin_email` and `admin_password` on the cloud cluster resources
  are now shown as write-only.

## v1.9.0
* **Breaking Change:** When the `CNP_AZURE_SQL_SLA_REVAMP` feature is enabled for the account, Azure SQL Database and
  Managed Instance SLAs in the `rubrik_sla_domain` resource follow the new V1/V2 model: a V2 (Rubrik-managed) SLA
  specifies a `backup_location` block instead of the top-level `archival` block, and the previous requirement that an
  Azure SQL Database SLA include an instant-archival location no longer applies. Accounts without the feature enabled
  are unaffected and keep the existing behavior. See the [v1.9.0 upgrade guide](upgrade_guide_v1.9.0.md).
  [[docs](../resources/sla_domain.md)]
* New resource added for `rubrik_aws_account_managed` which onboards an RSC-managed AWS account (Rubrik-hosted
  BaaS) up to the point of deploying the CloudFormation stack. It validates and registers the account with RSC and
  exports the CloudFormation `template_url` and `stack_name` needed to deploy the RSC cross-account stack with the
  AWS provider. Features and regions are chosen here and default to the full BaaS-supported set when omitted.
  [[docs](../resources/aws_account_managed.md)]
* New resource added for `rubrik_aws_account_managed_stack` which completes onboarding of an RSC-managed AWS
  account after its CloudFormation stack has been deployed. It waits for the account's features to connect and
  finishes BaaS onboarding, re-completes onboarding when RSC raises a permission version, and disables the
  account's features on destroy. [[docs](../resources/aws_account_managed_stack.md)]
* New data source added for `rubrik_objects` which returns every RSC hierarchy object matching a given
  `object_type`, without filtering by name. Only the `AzureNativeResourceGroup` object type is supported so far,
  optionally scoped to a single subscription via `subscription_id`. [[docs](../data-sources/objects.md)]
* Add support for V1 (Azure-managed, long-term retention) Azure SQL SLAs in the `rubrik_sla_domain` resource via a new
  `ltr_config` block in the `azure_sql_database_config` and `azure_sql_managed_instance_config` blocks, with weekly,
  monthly, and yearly retention. A V1 SLA omits the Rubrik snapshot schedule and backup location. Requires the
  `CNP_AZURE_SQL_SLA_REVAMP` feature. [[docs](../resources/sla_domain.md)]
* Add support for combining the Azure SQL Database and Azure SQL Managed Instance object types in a single
  `rubrik_sla_domain` (they may be combined with each other only, not with other object types), matching RSC.
  [[docs](../resources/sla_domain.md)]
* Add support for `retain_archive_logs_indefinitely` in the `oracle_config` block of the `rubrik_sla_domain` resource.
  [[docs](../resources/sla_domain.md)]
* Add a computed `backup_type` attribute to the `rubrik_sla_domain` resource, reporting whether an Azure SQL SLA's
  backups are Azure-managed (`NATIVE`, V1) or Rubrik-managed (`RUBRIK`, V2).
* Fix the description of `host_log_retention_unit` in the `oracle_config` block to document `MINUTES` and `HOURS` as
  valid values. [[docs](../resources/sla_domain.md)]

## v1.8.2
* **Breaking Change:** The `rubrik_custom_role` resource now requires the `VIEW_CLUSTER_REFERENCE` permission
  operation to be granted alongside `VIEW_CLUSTER`. RSC automatically adds `VIEW_CLUSTER_REFERENCE` whenever
  `VIEW_CLUSTER` is granted, so granting `VIEW_CLUSTER` alone resulted in perpetual drift. `VIEW_CLUSTER_REFERENCE`
  may still be granted on its own. See the [v1.8.2 upgrade guide](upgrade_guide_v1.8.2.md).
* Fix a bug in the `rubrik_data_center_archival_location_amazon_s3` resource where the `cloud_compute_settings`
  block was read from the `archival_proxy_settings` configuration. Specifying an `archival_proxy_settings` block
  caused the provider to crash, and any `cloud_compute_settings` values were silently ignored.

## v1.8.1
* Add support for the `SERVERS_AND_APPS` feature in the `rubrik_gcp_project` resource and the `rubrik_gcp_project`
  and `rubrik_gcp_permissions` data sources. The feature uses the `CLOUD_CLUSTER_ES` permission group and, unlike
  other GCP features, does not use the `BASIC` permission group.
  [[docs](../resources/gcp_project.md)]
* Fix a bug in the `rubrik_aws_cnp_account_attachments` resource where the deprecated `features` field, when omitted
  from the configuration, could be left as an unknown value after apply, causing Terraform to fail with a "Provider
  returned invalid result object after apply" error. The field is now populated from the cloud account during create.
* Fix ROLE_CHAINING handling in the `rubrik_aws_cnp_account` and `rubrik_aws_cnp_account_attachments` resources and the
  `rubrik_aws_cnp_permissions` data source. Role-chaining accounts surface the role under the `ROLE_CHAINING` artifact
  key instead of `CROSSACCOUNT`; see the [v1.8.1 upgrade guide](upgrade_guide_v1.8.1.md) for the expected one-time diff.

## v1.8.0
* Add support for the `AzureNativeResourceGroup` object type in the `polaris_object` data source. Pair with the
  new `subscription_id` field to resolve an Azure resource group to its RSC ID by `(subscription_id, name)`.
  [[docs](../data-sources/object.md)]
* New data source added for `rubrik_aws_permission_groups` which returns the permission groups available for a
  single RSC AWS feature, along with the IAM action statements that each permission group requires. Useful for
  programmatically discovering the available permission groups (for example, the `BASIC` and `RECOVERY` split on
  `RDS_PROTECTION`) at plan time.
  [[docs](../data-sources/aws_permission_groups.md)]
* New data source added for `rubrik_azure_permission_groups` which returns the permission groups available for a
  single RSC Azure feature, along with the Azure RBAC actions and data actions each permission group requires.
  Statements are tagged with their scope (`subscription` or `resource_group`) and kind (`action` or
  `data_action`). Useful for programmatically discovering the available permission groups at plan time.
  [[docs](../data-sources/azure_permission_groups.md)]
* Add support for Multi-AZ resiliency in the `rubrik_aws_cloud_cluster` and `rubrik_azure_cloud_cluster` resources.
  The new `az_resilient` field enables deploying clusters across multiple availability zones, and the new
  `subnet_az_config` block in `vm_config` specifies per-zone subnet mappings.
  [[docs](../resources/aws_cloud_cluster.md)] [[docs](../resources/azure_cloud_cluster.md)]
* Add write-only attributes for `admin_email` and `admin_password` in the `cluster_config` block of the
  `rubrik_aws_cloud_cluster` and `rubrik_azure_cloud_cluster` resources. The credentials are only consumed during
  initial cluster creation and are no longer persisted to state. Requires Terraform v1.11.0 or later.
  [[docs](../resources/aws_cloud_cluster.md)] [[docs](../resources/azure_cloud_cluster.md)]
* **Deprecated:** `features` field in the `rubrik_aws_cnp_account_attachments` resource. The set of features (and
  their permission groups) is now read from the cloud account managed by `rubrik_aws_cnp_account` when artifacts are
  registered, so this field no longer needs to track them. The field is retained for backwards compatibility and
  will be removed in a future major release.
* Add support for the `RECOVERY` permission group in the `RDS_PROTECTION` and `CLOUD_NATIVE_DYNAMODB_PROTECTION`
  features in the `rubrik_aws_account`, `rubrik_aws_cnp_account` and `rubrik_aws_cnp_account_attachments`
  resources. `RECOVERY` grants the elevated AWS permissions required to perform recovery operations.
* Deprecate the `rubrik_aws_cnp_account_trust_policy` resource. Use the `trust_policies` field of the
  `rubrik_aws_cnp_account` resource instead.
* Migrate the `rubrik_aws_account` data source to the Terraform Plugin Framework.
* Migrate the `rubrik_aws_cnp_account` resource to the Terraform Plugin Framework.
* Migrate the `rubrik_aws_cnp_account_attachments` resource to the Terraform Plugin Framework.
* Migrate the `rubrik_aws_cnp_artifacts` data source to the Terraform Plugin Framework.
* Migrate the `rubrik_aws_cnp_permissions` data source to the Terraform Plugin Framework.
* Add `moved {}` block support to the `rubrik_aws_cnp_account` and `rubrik_aws_cnp_account_attachments` resources.
  This enables in-place migration from the deprecated `polaris` prefixed resource types to the `rubrik` prefixed
  resource types via a Terraform `moved {}` block, without removing the resources from state and re-importing them.
  See the [v1.8.0 upgrade guide](upgrade_guide_v1.8.0.md) for migration instructions.
* Add Terraform search support for the `rubrik_aws_cnp_account` resource. Enables `terraform query` to discover AWS
  accounts onboarded via the AWS IAM roles workflow in RSC, including accounts not managed by Terraform. Supports
  filtering by account name and AWS account ID.
* Add Terraform search support for the `rubrik_aws_cnp_account_attachments` resource. Enables `terraform query` to
  discover AWS account attachments onboarded via the AWS IAM roles workflow in RSC, including attachments not managed by
  Terraform.
* New resource added for `rubrik_cluster_settings` which manages the CDM package download and upgrade lifecycle of a
  Rubrik cluster registered with RSC, including automatic multi-hop upgrades through intermediate releases.
  [[docs](../resources/cluster_settings.md)]
* Add Terraform search support for the `rubrik_cluster_settings` resource. Enables `terraform query` to discover the
  upgrade and download state of Rubrik clusters registered with RSC, including clusters not managed by Terraform.
  Supports filtering by cluster name and installed version.
* New data source added for `rubrik_cluster_settings` which returns the upgrade state of a single Rubrik cluster
  registered with RSC. [[docs](../data-sources/cluster_settings.md)]
* New data source added for `rubrik_cluster_versions` which lists the CDM releases available to a Rubrik cluster, for
  driving upgrades of the `rubrik_cluster_settings` resource. [[docs](../data-sources/cluster_versions.md)]

## v1.7.0
* Rename the provider from `rubrikinc/polaris` to `rubrikinc/rubrik`. All resources and data sources are now named with
  the `rubrik` prefix. The `polaris` prefixed names are kept as deprecated aliases for backwards compatibility and
  will be removed in a future release. See the [Upgrade Guide](upgrade_guide_v1.7.0.md) for migration instructions.
* Add `moved {}` block support to the `rubrik_custom_role`, `rubrik_role_assignment`, `rubrik_sso_group` and
  `rubrik_user` resources. This enables migration from the deprecated `polaris` prefixed resource types to the
  `rubrik` prefixed resource types via a Terraform `moved {}` block.
* Rename the provider environment variables from `RUBRIK_POLARIS_*` to `RUBRIK_*`. The `RUBRIK_POLARIS_*` variants
  continue to work via fallback. Likewise, `TF_LOG_PROVIDER_POLARIS` is replaced by `TF_LOG_PROVIDER_RUBRIK` (Terraform
  derives this from the provider name automatically) and `TF_LOG_PROVIDER_POLARIS_API` by `TF_LOG_PROVIDER_RUBRIK_API`.
* Add Terraform search support for the `polaris_custom_role` resource. Enables `terraform query` to discover custom
  roles in RSC, including roles not managed by Terraform.
* Add Terraform search support for the `polaris_user` resource. Enables `terraform query` to discover users in RSC,
  including users not managed by Terraform.
* Add Terraform search support for the `polaris_sso_group` resource. Enables `terraform query` to discover SSO groups
  in RSC, including groups not managed by Terraform. Supports filtering by name and auth domain ID.
* Improve handling of optional retention fields in the object-specific configuration blocks of the
  `polaris_sla_domain` resource (`sap_hana_config`, `db2_config`, `mssql_config`, `oracle_config`, `mongo_config`,
  `managed_volume_config`, `postgres_db_cluster_config`, `mysql_config`, `informix_config`, `gcp_cloud_sql_config`).
  Omitted retention fields are now left out of the API request instead of being sent with empty values.
* Improve state refresh for the `sap_hana_config`, `db2_config`, `oracle_config` and `informix_config` blocks of the
  `polaris_sla_domain` resource. Optional retention unit fields now mirror the schema default when the matching
  duration is unset, and the `storage_snapshot_config` block in `sap_hana_config` is only emitted when it has data.
  This removes spurious diffs after apply.
* Set the default for `log_archival_method` in the `db2_config` block of the `polaris_sla_domain` resource to
  `LOGARCHMETH1`, matching the RSC backend default. Previously, omitting the field produced a drift on subsequent
  plans because the API returned `LOGARCHMETH1` while the schema treated the field as unset.
