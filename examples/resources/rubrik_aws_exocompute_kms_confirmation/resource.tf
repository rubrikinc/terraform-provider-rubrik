terraform {
  required_providers {
    rubrik = {
      source = "rubrikinc/rubrik"
    }
    aws = {
      source = "hashicorp/aws"
    }
  }
}

variable "application_account_id" {
  type        = string
  description = "RSC UUID of the manually onboarded application account."
}

variable "host_account_id" {
  type        = string
  description = "RSC UUID of the Exocompute host account."
}

variable "application_role_arn" {
  type        = string
  description = "ARN of the existing cross-account IAM role registered with RSC for the application account. Use the role ARN from the application's AWS onboarding configuration."
}

variable "gateway_kms_key_arn" {
  type        = string
  default     = null
  description = "Optional primary multi-Region KMS key ARN in the application account. Leave unset for sharing only."
}

resource "rubrik_aws_exocompute" "application" {
  account_id            = var.application_account_id
  host_account_id       = var.host_account_id
  automated_key_sharing = true
  gateway_key_creation  = var.gateway_kms_key_arn == null ? null : true
  gateway_kms_key_arn   = var.gateway_kms_key_arn
}

# Configure the AWS provider to manage IAM in the application account.
resource "aws_iam_role_policy" "exocompute_kms" {
  name   = "rubrik-exocompute-kms-sharing"
  role   = basename(var.application_role_arn)
  policy = rubrik_aws_exocompute.application.kms_role_policy

  lifecycle {
    replace_triggered_by = [rubrik_aws_exocompute.application]
  }
}

resource "rubrik_aws_exocompute_kms_confirmation" "application" {
  account_id          = rubrik_aws_exocompute.application.account_id
  gateway_kms_key_arn = var.gateway_kms_key_arn == null ? null : rubrik_aws_exocompute.application.gateway_kms_key_arn

  depends_on = [aws_iam_role_policy.exocompute_kms]

  lifecycle {
    replace_triggered_by = [rubrik_aws_exocompute.application]
  }
}
