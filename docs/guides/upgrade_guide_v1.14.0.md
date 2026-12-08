---
page_title: "Upgrade Guide: v1.14.0"
---

# Upgrade Guide v1.14.0

Review the [changelog](changelog.md) before upgrading. Make sure your provider version constraint allows v1.14.0, then
run `terraform init -upgrade` and review `terraform plan`.

## Move an S3 data center archival location from the Polaris provider

The `rubrikinc/rubrik` provider still accepts the deprecated `polaris_data_center_archival_location_amazon_s3` name. To adopt
`rubrik_data_center_archival_location_amazon_s3` on Terraform 1.8 or later, configure `rubrikinc/rubrik`, rename the resource and its
references, and add a `moved` block:

```terraform
moved {
  from = polaris_data_center_archival_location_amazon_s3.archival_location
  to   = rubrik_data_center_archival_location_amazon_s3.archival_location
}
```

Review the plan before applying. No import is needed to move existing state.

## Corrected S3 compute proxy and endpoint settings

The S3 data center archival location now sends `compute_proxy_settings` independently of `archival_proxy_settings`,
uses `endpoint_settings` for S3 and KMS endpoints, and no longer misreads an immutability block as endpoint settings.

If your compute traffic relied on the archival proxy being copied implicitly, explicitly configure
`compute_proxy_settings` before updating the location. Otherwise the next update can remove the previously copied
compute proxy. Check the plan for updates that apply endpoint or compute-proxy settings that were previously ignored.
