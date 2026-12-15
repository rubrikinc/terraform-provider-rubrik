---
page_title: "rubrik_aws_cloud_cluster Resource - terraform-provider-rubrik"
subcategory: ""
description: |-
  The `rubrik_aws_cloud_cluster` resource creates an AWS cloud cluster using RSC.

This resource creates a Rubrik Cloud Data Management (CDM) cluster with elastic storage
in AWS using the specified configuration. The cluster will be deployed with the specified
number of nodes, instance types, and network configuration.

Exactly one `cluster_config` and one `vm_config` block are required.

-> **Note:** This resource creates actual AWS infrastructure. Destroying the
   resource removes the cluster's registration from RSC. It does not delete the
   cloud infrastructure, which must be cleaned up separately.

-> **Note:** The AWS account must be onboarded to RSC with the Server and Apps
   feature enabled before creating a cloud cluster.

-> **Note:** This resource requires **Terraform v1.11.0 or later** due to the use of write-only attributes for
   `admin_email` and `admin_password`.

-> **Note:** When destroying this resource, the cluster is deregistered from RSC. If the cluster has
   blocking conditions (active SLAs, global SLAs, or RCV locations), the removal fails and the
   conditions must be resolved first. `force_cluster_delete_on_destroy` only applies to
   disconnected clusters with blocking conditions, and must be applied before the resource is
   destroyed.
---

# rubrik_aws_cloud_cluster (Resource)

The `rubrik_aws_cloud_cluster` resource creates an AWS cloud cluster using RSC.

This resource creates a Rubrik Cloud Data Management (CDM) cluster with elastic storage
in AWS using the specified configuration. The cluster will be deployed with the specified
number of nodes, instance types, and network configuration.

Exactly one `cluster_config` and one `vm_config` block are required.

-> **Note:** This resource creates actual AWS infrastructure. Destroying the
   resource removes the cluster's registration from RSC. It does not delete the
   cloud infrastructure, which must be cleaned up separately.

-> **Note:** The AWS account must be onboarded to RSC with the Server and Apps
   feature enabled before creating a cloud cluster.

-> **Note:** This resource requires **Terraform v1.11.0 or later** due to the use of write-only attributes for
   `admin_email` and `admin_password`.

-> **Note:** When destroying this resource, the cluster is deregistered from RSC. If the cluster has
   blocking conditions (active SLAs, global SLAs, or RCV locations), the removal fails and the
   conditions must be resolved first. `force_cluster_delete_on_destroy` only applies to
   disconnected clusters with blocking conditions, and must be applied before the resource is
   destroyed.

## Example Usage

```terraform
# Create an AWS cloud cluster using RSC
resource "rubrik_aws_cloud_cluster" "example" {
  cloud_account_id     = "12345678-1234-1234-1234-123456789012"
  region               = "us-west-2"
  use_placement_groups = true

  cluster_config {
    cluster_name            = "my-cloud-cluster"
    admin_email             = "admin@example.com"
    admin_password          = "RubrikGoForward!"
    dns_name_servers        = ["8.8.8.8", "8.8.4.4"]
    dns_search_domains      = ["example.com"]
    ntp_servers             = ["pool.ntp.org"]
    num_nodes               = 3
    bucket_name             = "my-s3-bucket"
    enable_immutability     = true
    keep_cluster_on_failure = false
    timezone                = "America/Los_Angeles"
    location                = "Palo Alto, CA"
  }

  vm_config {
    cdm_version           = "9.4.0-p2-30507"
    instance_type         = "M6I_2XLARGE"
    instance_profile_name = "RubrikCloudClusterInstanceProfile"
    vpc_id                = "vpc-12345678"
    subnet_id             = "subnet-12345678"
    security_group_ids    = ["sg-12345678", "sg-45678901"]
  }
}

# Create an AWS cloud cluster with Multi-AZ resiliency
resource "rubrik_aws_cloud_cluster" "multi_az" {
  cloud_account_id     = "12345678-1234-1234-1234-123456789012"
  region               = "us-west-2"
  az_resilient         = true
  use_placement_groups = false

  cluster_config {
    cluster_name            = "my-multi-az-cluster"
    admin_email             = "admin@example.com"
    admin_password          = "RubrikGoForward!"
    dns_name_servers        = ["8.8.8.8", "8.8.4.4"]
    ntp_servers             = ["pool.ntp.org"]
    num_nodes               = 3
    bucket_name             = "my-s3-bucket"
    enable_immutability     = true
    keep_cluster_on_failure = false
  }

  vm_config {
    cdm_version           = "9.4.0-p2-30507"
    instance_type         = "M6I_2XLARGE"
    instance_profile_name = "RubrikCloudClusterInstanceProfile"
    vpc_id                = "vpc-12345678"
    security_group_ids    = ["sg-12345678", "sg-45678901"]

    subnet_az_config {
      availability_zone = "us-west-2a"
      subnet            = "subnet-11111111"
    }

    subnet_az_config {
      availability_zone = "us-west-2b"
      subnet            = "subnet-22222222"
    }

    subnet_az_config {
      availability_zone = "us-west-2c"
      subnet            = "subnet-33333333"
    }
  }
}
```


<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `cloud_account_id` (String) RSC cloud account ID (UUID). Changing this forces a new resource to be created.
- `region` (String) AWS region to deploy the cluster in. Changing this forces a new resource to be created.

### Optional

> **NOTE**: [Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) are supported in Terraform 1.11 and later.

- `az_resilient` (Boolean) Whether to deploy the cluster across multiple availability zones for AZ resiliency. When enabled, `subnet_az_config` blocks must be specified in `vm_config` and `use_placement_groups` must be false. Changing this forces a new resource to be created.
- `cluster_config` (Block List) Configuration for the cloud cluster. (see [below for nested schema](#nestedblock--cluster_config))
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `use_placement_groups` (Boolean) Whether to use placement groups for the cluster. Cannot be used with `az_resilient`. Changing this forces a new resource to be created.
- `vm_config` (Block List) VM configuration for the cluster nodes. (see [below for nested schema](#nestedblock--vm_config))

### Read-Only

- `id` (String) Cloud cluster ID (UUID).

<a id="nestedblock--cluster_config"></a>
### Nested Schema for `cluster_config`

Required:

> **NOTE**: [Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) are supported in Terraform 1.11 and later.

- `admin_email` (String, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) Bare email address for the cluster admin user (for example, `user@example.com`). Do not include a display name or angle brackets. Changing this value will have no effect on the cluster.
- `admin_password` (String, Sensitive, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) Password for the cluster admin user. Changing this value will have no effect on the cluster.
- `bucket_name` (String) Name of the S3 bucket to use for the cluster. Changing this forces a new resource to be created.
- `cluster_name` (String) Unique name to assign to the cloud cluster.
- `dns_name_servers` (Set of String) DNS name servers for the cluster.
- `enable_immutability` (Boolean) Whether to enable immutability and object lock for the S3 bucket. Changing this forces a new resource to be created.
- `keep_cluster_on_failure` (Boolean) Whether to keep the cluster on failure (can be useful for troubleshooting). Changing this forces a new resource to be created.
- `ntp_servers` (Set of String) NTP servers for the cluster.
- `num_nodes` (Number) Number of nodes in the cluster. Must be 1 or at least 3, two nodes are not supported. Changing this forces a new resource to be created.

Optional:

- `dns_search_domains` (Set of String) DNS search domains for the cluster. If RSC reports no search domains, this is an empty set in state.
- `dynamic_scaling_enabled` (Boolean) Whether to enable dynamic scaling for the cluster. Requires CDM Version 9.5+. Changing this forces a new resource to be created.
- `force_cluster_delete_on_destroy` (Boolean) Whether to force removal of the cluster's RSC registration when this resource is destroyed. This does not delete the cloud infrastructure. Only applies to disconnected clusters with blocking conditions. The value must be applied before the resource is destroyed.
- `location` (String) Location for the cluster. This is free text, RSC will map it to the closest possible location e.g. Palo Alto, CA.
- `timezone` (String) Timezone for the cluster using IANA standard format e.g. America/Los_Angeles, Europe/Paris, etc.


<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.


<a id="nestedblock--vm_config"></a>
### Nested Schema for `vm_config`

Required:

- `cdm_version` (String) CDM version to use. This is a create-time input, it is not updated when the cluster is upgraded outside of Terraform. Changing this forces a new resource to be created.
- `instance_profile_name` (String) AWS instance profile name for the cluster nodes. Changing this forces a new resource to be created.
- `instance_type` (String) AWS instance type for the cluster nodes. Changing this forces a new resource to be created. Possible values are `M5_4XLARGE`, `M6I_2XLARGE`, `M6I_4XLARGE`, `M6I_8XLARGE`, `R6I_4XLARGE`, `M6A_2XLARGE`, `M6A_4XLARGE`, `M6A_8XLARGE`, `R6A_4XLARGE`, `M7I_2XLARGE`, `M7I_4XLARGE`, `R7I_4XLARGE`, `M7A_2XLARGE`, `M7A_4XLARGE` and `R7A_4XLARGE`.
- `security_group_ids` (Set of String) AWS security group IDs for the cluster nodes. Changing this forces a new resource to be created.
- `vpc_id` (String) AWS VPC ID where the cluster will be deployed. Changing this forces a new resource to be created.

Optional:

- `subnet_az_config` (Block List) Subnet and availability zone pairs for Multi-AZ deployments. Required when `az_resilient` is true. Each block specifies a subnet and its availability zone. Changing this forces a new resource to be created. (see [below for nested schema](#nestedblock--vm_config--subnet_az_config))
- `subnet_id` (String) AWS subnet ID where the cluster nodes will be deployed. Required when `az_resilient` is false. Changing this forces a new resource to be created.
- `vm_type` (String) VM type for the cluster. Changing this forces a new resource to be created. Possible values are `STANDARD`, `DENSE` and `EXTRA_DENSE`. `DENSE` is recommended for CCES.

Read-Only:

- `cdm_product` (String) CDM Product Code. This is a read-only field and computed based on the CDM version.

<a id="nestedblock--vm_config--subnet_az_config"></a>
### Nested Schema for `vm_config.subnet_az_config`

Required:

- `availability_zone` (String) Availability zone name.
- `subnet` (String) Subnet ID for this availability zone.

## Import

Import by RSC cluster UUID. Import requires the original RSC create record with a supported network layout. Match
the recorded create-time settings in your configuration and review the plan before applying it. A difference in an
immutable setting, such as the instance type or the original CDM version, plans replacement. The original CDM version
can differ from the installed version if the cluster was upgraded.

If RSC did not record `vm_type`, explicitly set `vm_config.vm_type` to the cluster's existing type before planning. The
first apply records that value without changing the cluster. The default for new clusters does not apply to this import.
The write-only administrator settings are never saved in state.

In Terraform v1.12.0 and later, the [`import` block](https://developer.hashicorp.com/terraform/language/import) can be used with the `identity` attribute, for example:

```terraform
import {
  to = rubrik_aws_cloud_cluster.cluster
  identity = {
    id = "bf1e49fe-7ef4-4cff-b36b-237c7ea4aab1"
  }
}
```

<!-- schema generated by tfplugindocs -->
### Identity Schema

#### Required

- `id` (String) Cloud cluster ID (UUID).


In Terraform v1.5.0 and later, the [`import` block](https://developer.hashicorp.com/terraform/language/import) can be used with the `id` attribute, for example:

```terraform
import {
  to = rubrik_aws_cloud_cluster.cluster
  id = "bf1e49fe-7ef4-4cff-b36b-237c7ea4aab1"
}
```


The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
% terraform import rubrik_aws_cloud_cluster.cluster bf1e49fe-7ef4-4cff-b36b-237c7ea4aab1
```
