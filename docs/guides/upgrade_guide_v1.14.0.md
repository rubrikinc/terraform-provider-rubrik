---
page_title: "Upgrade Guide: v1.14.0"
---

# Upgrade Guide v1.14.0

Review the [changelog](changelog.md) before upgrading. Make sure your provider version constraint allows v1.14.0, then
run `terraform init -upgrade` and review `terraform plan`.

## Move a data center AWS account from the Polaris provider

The `rubrikinc/rubrik` provider still accepts the deprecated `polaris_data_center_aws_account` name. To adopt
`rubrik_data_center_aws_account` on Terraform 1.8 or later, configure `rubrikinc/rubrik`, rename the resource and its
references, and add a `moved` block. Keep the resource arguments unchanged.

```terraform
moved {
  from = polaris_data_center_aws_account.account
  to   = rubrik_data_center_aws_account.account
}
```

Review the plan before applying it. The move should not create or delete the account, and no import is needed. If
you are migrating other resources from Polaris, see the [provider migration options](upgrade_guide_v1.13.1.md#if-you-are-coming-from-the-rubrikincpolaris-provider).
