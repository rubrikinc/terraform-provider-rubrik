variable "application_account_id" {
  type        = string
  description = "RSC UUID of the application account onboarded through a single-account CloudFormation stack."
}

variable "host_account_id" {
  type        = string
  description = "RSC UUID of the Exocompute host account."
}

resource "rubrik_aws_exocompute" "cft_application" {
  account_id            = var.application_account_id
  host_account_id       = var.host_account_id
  automated_key_sharing = true
}

output "cloud_formation_url" {
  description = "Open this URL in AWS to review and approve the KMS sharing stack update."
  value       = rubrik_aws_exocompute.cft_application.cloud_formation_url
  sensitive   = true
}
