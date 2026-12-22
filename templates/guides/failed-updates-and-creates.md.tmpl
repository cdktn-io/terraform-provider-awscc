---
subcategory: ""
layout: "aws"
page_title: "Recovering from failed updates and creates"
description: |-
  Updates that a service refuses, creates that fail halfway, and validation errors in conditional lists.
---

# Recovering from failed updates and creates

Terraform has no rollback. When a resource fails, the changes made before it stay, and you fix the cause and apply again. This guide covers the cases where applying again is not enough.

Each section names the `cdktn-io/awscc` versions it applies to.

## A Lambda function moves from inline code to S3

Seen with 1.112.1. The plan shows an update in place, and the apply fails:

```
Please do not provide other FunctionCode parameters when providing a ZipFile. (Service: Lambda, Status Code: 400) ErrorCode: InvalidRequest
```

A function created with `code.zip_file` cannot change to `code.s3_bucket` and `code.s3_key` in place. Replace it:

```shell
terraform apply -replace=awscc_lambda_function.handler
```

The function does not exist for a short time during the replacement. To avoid this error later, use S3 code from the start:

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

variable "handler_role_arn" {
  type = string
}

resource "awscc_lambda_function" "handler" {
  role    = var.handler_role_arn
  runtime = "nodejs22.x"
  handler = "index.handler"
  code = {
    s3_bucket = "my-app-artifacts"
    s3_key    = "handler-1.0.0.zip"
  }
}
```

## A failed create blocks every plan

Seen with 1.112.1. When a create fails, Terraform can keep the resource in the state as tainted. The next plan first reads the resource. If the read fails with the same error, for example `AccessDenied`, no plan succeeds any more, not even one that fixes the problem.

1. Check in AWS whether the object exists. Delete it there if it does, because step 2 makes Terraform forget it.
2. Remove the resource from the state:

    ```shell
    terraform state rm awscc_ssm_parameter.example
    ```

3. Fix the cause and apply again.

## A required list may not be empty

Applies to 1.112.1 and earlier. The provider leaves an empty list out of the request, and AWS reports the argument as missing. An example is an ECS cluster without a default capacity provider strategy:

```
Model validation failed (#: required key [DefaultCapacityProviderStrategy] not found)
```

Versions after 1.112.1 send the empty list. With an older version, write at least one element:

```terraform
resource "awscc_ecs_cluster" "main" {}

resource "awscc_ecs_cluster_capacity_provider_associations" "main" {
  cluster            = awscc_ecs_cluster.main.id
  capacity_providers = ["FARGATE"]
  default_capacity_provider_strategy = [
    { capacity_provider = "FARGATE", weight = 1 }
  ]
}
```

## A conditional list element fails validation

Seen with 1.112.1. A list element that depends on a variable fails `terraform validate`:

```
Error: Missing Attribute Value

lifecycle_configuration.rules[1].status: value must be configured
```

This happens with a condition inside the list, such as `rules = [local.expire, var.cleanup ? local.cleanup : null]`. The value of the variable is not known at validation, so the provider sees an element without its required arguments. Make the whole list conditional:

```terraform
variable "cleanup" {
  type    = bool
  default = false
}

locals {
  expire  = { id = "expire", status = "Enabled", expiration_in_days = 365 }
  cleanup = { id = "cleanup", status = "Enabled", prefix = "tmp/", expiration_in_days = 1 }
}

resource "awscc_s3_bucket" "logs" {
  lifecycle_configuration = {
    rules = concat([local.expire], var.cleanup ? [local.cleanup] : [])
  }
}
```

## Errors that a newer version fixes

| Error | Fixed in |
| --- | --- |
| `Setting SuspendedProcesses is currently not available` on an Auto Scaling group update | 1.112.0 |
| `Duplicate List Value` for two different elements with values that are not known yet | 1.112.0 |
| `required key [...] not found` for an empty required list | the first version after 1.112.1 |

`hashicorp/awscc` numbers its versions separately. These fixes are in `cdktn-io/awscc`.
