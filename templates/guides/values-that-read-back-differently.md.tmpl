---
subcategory: ""
layout: "aws"
page_title: "Fixing plans that always show a change"
description: |-
  Values that AWS returns in another form than the one you wrote, and how to write them.
---

# Fixing plans that always show a change

Some services accept a value in one form and return it in another. Terraform compares the two texts and plans an update, although nothing changed. The apply succeeds, and the next plan shows the same update again.

This guide lists the known cases and the form to write. It applies to `cdktn-io/awscc` 1.112.1.

## Find the cases in your configuration

Run a plan directly after an apply. It must be empty:

```shell
terraform apply
terraform plan -detailed-exitcode   # exit code 0: no changes, 2: changes
```

For each change that remains, the left side of the arrow is the form that AWS returns. In most cases the fix is to write that form.

## Values to write in the returned form

| Resource and argument | You wrote | AWS returns | Write |
| --- | --- | --- | --- |
| `awscc_codebuild_project` `encryption_key` | `alias/aws/s3` | the ARN of the alias | the ARN |
| `awscc_codepipeline_pipeline` action `configuration` | booleans and numbers | strings | strings |
| `awscc_lambda_event_source_mapping` `function_name` | the function name | the function ARN | the ARN |
| `awscc_cloudfront_distribution` `custom_error_responses` | any order | sorted by error code | sorted by error code |
| `awscc_s3_bucket_policy` with a CloudFront origin access identity | `CanonicalUser` | the [identity's ARN](https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/private-content-restricting-access-to-s3.html) as `AWS` principal | the ARN |

An example for a CodeBuild project and an event source mapping:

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

variable "account_id" {
  type = string
}

variable "build_role_arn" {
  type = string
}

variable "function_arn" {
  type = string
}

resource "awscc_codebuild_project" "build" {
  service_role = var.build_role_arn
  artifacts    = { type = "NO_ARTIFACTS" }
  source       = { type = "NO_SOURCE", build_spec = "version: 0.2" }
  environment = {
    type         = "LINUX_CONTAINER"
    compute_type = "BUILD_GENERAL1_SMALL"
    image        = "aws/codebuild/standard:7.0"
  }

  # Not "alias/aws/s3".
  encryption_key = "arn:aws:kms:us-east-1:${var.account_id}:alias/aws/s3"
}

resource "awscc_sqs_queue" "jobs" {}

resource "awscc_lambda_event_source_mapping" "jobs" {
  event_source_arn = awscc_sqs_queue.jobs.arn

  # The ARN, not the name.
  function_name = var.function_arn
}
```

In a CodePipeline action, quote every value of `configuration`:

```terraform
locals {
  source_configuration = jsonencode({
    S3Bucket             = "my-app-source"
    S3ObjectKey          = "app.zip"
    PollForSourceChanges = "false" # not false
  })
}
```

~> **NOTE:** With `restart_execution_on_update = true`, every update of a pipeline starts a new execution. If the pipeline deploys its own configuration, a value that never settles makes it restart without end.

## Values that you have to ignore

**CloudWatch dashboards.** `awscc_cloudwatch_dashboard` compares `dashboard_body` as text, and CloudWatch returns the JSON with its keys in another order. Ignore the argument:

```terraform
resource "awscc_cloudwatch_dashboard" "app" {
  dashboard_name = "my-app"
  dashboard_body = jsonencode({
    widgets = [{
      type       = "text"
      width      = 6
      height     = 2
      properties = { markdown = "# My app" }
    }]
  })

  lifecycle {
    ignore_changes = [dashboard_body]
  }
}
```

Terraform then also ignores your own edits. To publish a new body, remove the `lifecycle` block for one apply.

**S3 lifecycle rules.** A rule that has both `expired_object_delete_marker` and `noncurrent_version_expiration` can read back without `expired_object_delete_marker`. Leave that argument out if you do not need it. If you do, add `ignore_changes = [lifecycle_configuration]` to the bucket, with the same effect on your own edits.

## CloudFront cache times: no fix in the configuration

A CloudFront cache behavior with a `cache_policy_id` shows this in every plan:

```
min_ttl     = 0
default_ttl = 86400
max_ttl     = 31536000
```

The provider fills in these defaults, and CloudFront does not return them when a cache policy is set. Neither setting the three values nor `ignore_changes` removes the change from the plan. Each apply sends the same update to the distribution again.
