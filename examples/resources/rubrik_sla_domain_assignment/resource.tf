data "rubrik_sla_domain" "bronze" {
  name = "bronze"
}

# Create a tag rule for AWS EC2 instances.
resource "rubrik_tag_rule" "aws_bronze" {
  name        = "aws-bronze"
  object_type = "AWS_EC2_INSTANCE"

  tag {
    key    = "backup"
    values = ["true"]
  }
}

# Create a tag rule for Azure VM instances.
resource "rubrik_tag_rule" "azure_bronze" {
  name        = "azure-bronze"
  object_type = "AZURE_VIRTUAL_MACHINE"

  tag {
    key    = "backup"
    values = ["true"]
  }
}

# Assign the tag rules to the bronze SLA domain.
resource "rubrik_sla_domain_assignment" "bronze" {
  sla_domain_id = data.rubrik_sla_domain.bronze.id

  object_ids = [
    rubrik_tag_rule.aws_bronze.id,
    rubrik_tag_rule.azure_bronze.id,
  ]
}

# Create a tag rule for development instances that should not be protected.
resource "rubrik_tag_rule" "dev_instances" {
  name        = "dev-instances"
  object_type = "AWS_EC2_INSTANCE"

  tag {
    key    = "environment"
    values = ["dev"]
  }
}

# Mark development instances as Do Not Protect.
resource "rubrik_sla_domain_assignment" "unprotected" {
  assignment_type             = "doNotProtect"
  existing_snapshot_retention = "RETAIN_SNAPSHOTS"

  object_ids = [
    rubrik_tag_rule.dev_instances.id,
  ]
}

# Protect every Apache Iceberg table in an AWS Glue database. An SLA Domain
# assigned to a database is inherited by the tables in it, including tables
# created later. The workload must be set to the type of the tables, since a
# database is a container object.
data "rubrik_sla_domain" "iceberg" {
  name = "glue-iceberg"
}

data "rubrik_object" "glue_database" {
  name        = "sales"
  object_type = "GlueIcebergDatabase"
}

resource "rubrik_sla_domain_assignment" "glue_database" {
  sla_domain_id = data.rubrik_sla_domain.iceberg.id
  workload      = "GLUE_ICEBERG_TABLE"
  object_ids    = [data.rubrik_object.glue_database.id]
}
