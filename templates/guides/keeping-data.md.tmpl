---
subcategory: ""
layout: "aws"
page_title: "Keeping data when Terraform destroys or replaces a resource"
description: |-
  How to keep buckets, tables and databases that Terraform would delete, and how to take snapshots first.
---

# Keeping data when Terraform destroys or replaces a resource

Terraform deletes a resource when you destroy the configuration, when you remove the resource, and when a change forces a replacement. In CloudFormation, `DeletionPolicy` protects data in these cases. This guide shows how to get the same protection with this provider.

The behavior on this page comes from Terraform and OpenTofu, so it does not depend on the provider version.

## Keep the resource with `destroy = false`

```terraform
terraform {
  required_providers {
    awscc = {
      source  = "cdktn-io/awscc"
      version = "~> 1.112"
    }
  }
}

provider "awscc" {
  region = "us-east-1"
}

resource "awscc_s3_bucket" "data" {
  lifecycle {
    destroy = false
  }
}
```

Terraform now forgets the bucket instead of deleting it: the bucket leaves the state and stays in AWS. You need these versions:

| Tool | Version | Why not earlier |
| --- | --- | --- |
| Terraform | 1.16.3 or later | before 1.16.0 `validate` refuses the argument; before 1.16.3 a replacement with `create_before_destroy` fails to plan |
| OpenTofu | 1.12.4 or later | before 1.12.0 the argument does not exist; before 1.12.4 `plan -out` of a replacement fails with `invalid change action ForgetThenCreate` |

Set `required_version` to the floor of the tool that you use.

## What happens in each case

| Action | Terraform | OpenTofu |
| --- | --- | --- |
| `destroy` | keeps the object, exit code 0 with a warning | keeps the object, exit code 1 |
| A change that forces a replacement | keeps the old object, creates a new one | the same |
| You remove the resource block | **deletes the object** | keeps the object |

- **OpenTofu exit code.** `tofu destroy` ends with `Destroy was successful but left behind forgotten instances`. Pass `-suppress-forget-errors` to get exit code 0.
- **Replacement.** The new resource is empty. The data stays in the old one, which Terraform no longer knows. If the resource has a fixed name, the create fails, because the old object still has that name. See [Naming resources and planning for replacement](https://registry.terraform.io/providers/cdktn-io/awscc/latest/docs/guides/naming-and-replacement).
- **Costs.** AWS keeps charging for objects that Terraform has forgotten. Note their names before you destroy.

## Remove a resource from the configuration

Terraform reads `destroy = false` from the configuration, so the protection is gone when you delete the block. Replace the block with a `removed` block instead:

```terraform
removed {
  from = awscc_s3_bucket.old_reports

  lifecycle {
    destroy = false
  }
}
```

After the apply you can delete the `removed` block.

## Take a snapshot before you delete a database

CloudFormation can take a final snapshot of [some types](https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-attribute-deletionpolicy.html), such as RDS, Neptune, Redshift, ElastiCache and EBS volumes. The Cloud Control API that this provider uses has [no such option](https://docs.aws.amazon.com/cloudcontrolapi/latest/APIReference/API_DeleteResource.html) in its delete request. Do not count on a final snapshot.

Keep the database with `destroy = false`, and delete it yourself:

```terraform
resource "awscc_rds_db_instance" "main" {
  engine                      = "postgres"
  db_instance_class           = "db.t4g.micro"
  allocated_storage           = "20"
  master_username             = "app"
  manage_master_user_password = true

  lifecycle {
    destroy = false
  }
}
```

1. Run `terraform destroy`. The database leaves the state and keeps running.
2. Delete it with a final snapshot:

```shell
aws rds delete-db-instance \
  --db-instance-identifier <identifier> \
  --final-db-snapshot-identifier <snapshot name>
```
