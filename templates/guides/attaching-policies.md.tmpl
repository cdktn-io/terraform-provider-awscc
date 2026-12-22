---
subcategory: ""
layout: "aws"
page_title: "Attaching IAM and resource policies"
description: |-
  How to attach managed, inline, queue and topic policies so that destroy and replacement work.
---

# Attaching IAM and resource policies

Where you write a policy attachment decides whether Terraform can later delete the policy. This guide shows the forms that destroy and replace cleanly, and the resources to use for the CloudFormation policy types that this provider does not have.

The behavior on this page was seen with `cdktn-io/awscc` 1.112.1 on Terraform 1.17.0 and OpenTofu 1.13.2.

## Attach managed policies from the role

`awscc_iam_managed_policy` has the arguments `roles`, `users` and `groups`. Do not use them. The delete that Cloud Control runs does not detach the policy first, so a destroy or a replacement of the policy fails:

```
Cannot delete a policy attached to entities. (Service: Iam, Status Code: 409, ...) ErrorCode: GeneralServiceException
```

List the policy on the role instead:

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

resource "awscc_iam_managed_policy" "read_reports" {
  policy_document = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = "s3:GetObject"
      Resource = "arn:aws:s3:::my-app-reports/*"
    }]
  })

  lifecycle {
    create_before_destroy = true
  }
}

resource "awscc_iam_role" "worker" {
  assume_role_policy_document = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "lambda.amazonaws.com" }
    }]
  })

  managed_policy_arns = [awscc_iam_managed_policy.read_reports.policy_arn]
}
```

This gives the right order in both cases:

- **Destroy:** the role goes first and takes the attachment with it. Then the policy can be deleted.
- **Replacement of the policy:** `create_before_destroy` creates the new policy, then the role moves to it, then the old policy is deleted.

Leave `managed_policy_name` out. With a fixed name, the new policy collides with the old one. See [Naming resources and planning for replacement](https://registry.terraform.io/providers/cdktn-io/awscc/latest/docs/guides/naming-and-replacement).

`awscc_iam_user` and `awscc_iam_group` have the same `managed_policy_arns` argument.

~> **NOTE:** A role that sets `managed_policy_arns` owns its list of managed policies. A policy that something else attached to the role shows up in the plan and is detached at the next apply. Attach every managed policy of a role in one place.

~> **NOTE:** To take the last managed policy off a role, set `managed_policy_arns = []`. If you remove the argument instead, the plan shows no change and the role keeps the policy.

A policy document that refers to the role in `managed_policy_arns`, for example to its ARN, makes a dependency cycle. Write the ARN from fixed values in that case, or use an inline policy.

### Repairing a policy that cannot be deleted

If a destroy already failed with the error above, detach the policy and run the destroy again:

```shell
aws iam list-entities-for-policy --policy-arn <policy arn>
aws iam detach-role-policy --role-name <role name> --policy-arn <policy arn>
```

## Inline policies

CloudFormation has one `AWS::IAM::Policy` for many roles. This provider has no `awscc_iam_policy`. Use one `awscc_iam_role_policy` for each role, or `awscc_iam_user_policy` and `awscc_iam_group_policy` for users and groups. `for_each` keeps the document in one place:

```terraform
resource "awscc_iam_role_policy" "write_logs" {
  for_each = {
    worker = awscc_iam_role.worker.role_name
  }

  role_name   = each.value
  policy_name = "write-logs"
  policy_document = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
      Resource = "*"
    }]
  })
}
```

~> **NOTE:** Write the `for_each` keys as fixed text, as `worker` above. Terraform must know the keys at plan time, and names and ARNs of new resources are not known then.

## Queue and topic policies

There is also no `awscc_sqs_queue_policy` and no `awscc_sns_topic_policy`. Use one inline policy resource for each queue or topic:

```terraform
resource "awscc_sns_topic" "events" {}

resource "awscc_sqs_queue" "jobs" {}

resource "awscc_sqs_queue_inline_policy" "jobs" {
  queue = awscc_sqs_queue.jobs.queue_url
  policy_document = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sqs:SendMessage"
      Principal = { Service = "sns.amazonaws.com" }
      Resource  = awscc_sqs_queue.jobs.arn
      Condition = { ArnEquals = { "aws:SourceArn" = awscc_sns_topic.events.topic_arn } }
    }]
  })
}

resource "awscc_sns_topic_inline_policy" "events" {
  topic_arn = awscc_sns_topic.events.topic_arn
  policy_document = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sns:Publish"
      Principal = { Service = "events.amazonaws.com" }
      Resource  = awscc_sns_topic.events.topic_arn
    }]
  })
}
```
