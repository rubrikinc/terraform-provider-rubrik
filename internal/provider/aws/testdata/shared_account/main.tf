# Onboards the AWS account shared by the AWS acceptance tests that need an
# onboarded account but don't test the onboarding itself. TestMain applies and
# destroys this configuration, see main_test.go.
#
# The Rubrik provider is a pinned release from the Terraform Registry, not the
# build under test. Onboarding is tested separately by the onboarding tests.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0.0"
    }
    rubrik = {
      source  = "rubrikinc/rubrik"
      version = "= 1.13.1"
    }
  }
}

# Path to the AWS account test configuration file, the file pointed to by
# TEST_AWSACCOUNT_FILE.
variable "account_file" {
  type = string
}

locals {
  account = jsondecode(file(var.account_file))

  # us-east-2 is used by the exocompute and the data source tests.
  regions = distinct(compact(["us-east-2", try(local.account.archival.region, "")]))

  features = {
    CLOUD_DISCOVERY                 = ["BASIC"]
    CLOUD_NATIVE_ARCHIVAL           = ["BASIC"]
    CLOUD_NATIVE_PROTECTION         = ["BASIC"]
    CLOUD_NATIVE_UEM_KEY_MANAGEMENT = ["BASIC"]
    EXOCOMPUTE                      = ["BASIC", "RSC_MANAGED_CLUSTER"]
  }
}

data "rubrik_aws_cnp_artifacts" "artifacts" {
  dynamic "feature" {
    for_each = local.features
    content {
      name              = feature.key
      permission_groups = feature.value
    }
  }
}

data "rubrik_aws_cnp_permissions" "permissions" {
  for_each = data.rubrik_aws_cnp_artifacts.artifacts.role_keys
  role_key = each.key

  dynamic "feature" {
    for_each = local.features
    content {
      name              = feature.key
      permission_groups = feature.value
    }
  }
}

resource "rubrik_aws_cnp_account" "account" {
  name      = local.account.accountName
  native_id = local.account.accountId
  regions   = local.regions

  dynamic "feature" {
    for_each = local.features
    content {
      name              = feature.key
      permission_groups = feature.value
    }
  }
}

resource "rubrik_aws_cnp_account_trust_policy" "trust_policy" {
  for_each   = data.rubrik_aws_cnp_artifacts.artifacts.role_keys
  account_id = rubrik_aws_cnp_account.account.id
  role_key   = each.key
}

locals {
  # One entry per customer managed policy of each role. Names colliding within
  # a role are suffixed with a short hash of the policy.
  customer_managed_policies = merge([
    for key, value in data.rubrik_aws_cnp_permissions.permissions : {
      for p in value.customer_managed_policies : (
        length([for v in value.customer_managed_policies : v if v.name == p.name]) > 1 ? "${p.name}-${substr(sha256(p.policy), 0, 8)}" : p.name
        ) => {
        role_key = key
        policy   = p.policy
      }
    }
  ]...)
}

resource "aws_iam_role" "role" {
  for_each           = data.rubrik_aws_cnp_artifacts.artifacts.role_keys
  assume_role_policy = rubrik_aws_cnp_account_trust_policy.trust_policy[each.key].policy

  # AWS limits name_prefix to 38 characters, which some role keys exceed. The
  # rubrik-polaris- prefix is needed because the service control policy of the
  # test AWS organization denies ec2:CreateSecurityGroup, which the exocompute
  # tests need, to roles whose names don't match an allowed pattern.
  name_prefix = "${substr("rubrik-polaris-${lower(each.key)}", 0, 37)}-"
}

resource "aws_iam_policy" "policy" {
  for_each    = local.customer_managed_policies
  name_prefix = "tfacc-shared-${each.key}-"
  policy      = each.value.policy
}

resource "aws_iam_role_policy_attachment" "policy" {
  for_each   = local.customer_managed_policies
  role       = aws_iam_role.role[each.value.role_key].name
  policy_arn = aws_iam_policy.policy[each.key].arn
}

resource "aws_iam_role_policy_attachments_exclusive" "role" {
  for_each  = data.rubrik_aws_cnp_permissions.permissions
  role_name = aws_iam_role.role[each.key].name

  policy_arns = concat(
    each.value.managed_policies,
    [for k, v in local.customer_managed_policies : aws_iam_policy.policy[k].arn if v.role_key == each.key]
  )
}

# Instance profile keys match the key of the role they use.
resource "aws_iam_instance_profile" "profile" {
  for_each    = data.rubrik_aws_cnp_artifacts.artifacts.instance_profile_keys
  name_prefix = "${substr("tfacc-shared-${lower(each.key)}", 0, 37)}-"
  role        = aws_iam_role.role[each.key].name
}

resource "rubrik_aws_cnp_account_attachments" "attachments" {
  account_id = rubrik_aws_cnp_account.account.id
  features   = rubrik_aws_cnp_account.account.feature.*.name

  dynamic "instance_profile" {
    for_each = aws_iam_instance_profile.profile
    content {
      key  = instance_profile.key
      name = instance_profile.value["arn"]
    }
  }

  dynamic "role" {
    for_each = aws_iam_role.role
    content {
      key         = role.key
      arn         = role.value["arn"]
      permissions = data.rubrik_aws_cnp_permissions.permissions[role.key].id
    }
  }

  depends_on = [
    aws_iam_role_policy_attachment.policy,
    aws_iam_role_policy_attachments_exclusive.role,
  ]
}

output "cloud_account_id" {
  value = rubrik_aws_cnp_account.account.id
}
