---
subcategory: ""
layout: "aws"
page_title: "Naming resources and planning for replacement"
description: |-
  When to set a name on awscc resources, and what a name does to a replacement.
---

# Naming resources and planning for replacement

This provider creates resources through the AWS Cloud Control API. Cloud Control does not name resources the way CloudFormation does, and a name you choose yourself changes what happens when Terraform replaces the resource. This guide shows when to set a name and how to keep replacements working.

The behavior on this page was seen with `cdktn-io/awscc` 1.112.1.

## What you get without a name

Most types accept a missing name. The resource then gets a random string of letters and digits, not CloudFormation's `<stack>-<logical id>-<suffix>`. This is not an error, and it is the safest choice for resources that Terraform may have to replace.

Set a name when people, IAM policies or other systems have to find the resource by name.

## Types that need a name

**EventBridge rules.** `name` is optional in the schema, but a create without it fails:

```
Cannot invoke "java.lang.CharSequence.length()" because "this.text" is null. ErrorCode: InternalFailure
```

Always set it. A rule name has [at most 64 characters](https://docs.aws.amazon.com/eventbridge/latest/APIReference/API_PutRule.html).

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

resource "awscc_events_rule" "nightly" {
  name                = "my-app-nightly"
  schedule_expression = "rate(1 day)"
}
```

**CloudFormation stacks.** `awscc_cloudformation_stack` requires `stack_name`, so `terraform validate` reports a missing one.

## What a name does to a replacement

Some arguments cannot change in place. When one of them changes, Terraform replaces the resource, by default by deleting the old one first and then creating the new one.

- **The default order works with a fixed name**, but the resource does not exist for a short time. An EventBridge rule that you rename, for example, matches no events in that time.
- **`create_before_destroy` does not work with a fixed name.** The old resource still holds the name when Terraform creates the new one. CloudFormation has [the same limit](https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-properties-name.html): to replace a resource with a custom name, you give it a new name.
- **Adding or changing a name** on a deployed resource is itself a replacement if the service cannot rename it. For a bucket or a table that means a new, empty one. Read the plan before you apply.

~> **NOTE:** A name can stay in use after a destroy. A resource that you [kept on purpose](https://registry.terraform.io/providers/cdktn-io/awscc/latest/docs/guides/keeping-data) still has its name. Amazon SQS asks you to [wait at least 60 seconds](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/APIReference/API_DeleteQueue.html) before you create a queue with the name of a deleted one.

## Combining a readable name with `create_before_destroy`

Put a hash of the arguments that force a replacement into the name. When one of them changes, the name changes too, and the old and the new resource can exist side by side. A target group is a common case, because a listener that uses it prevents its delete:

```terraform
variable "vpc_id" {
  type = string
}

locals {
  # The arguments that force a replacement, except the name.
  web_target_group = {
    port        = 8080
    protocol    = "HTTP"
    target_type = "ip"
    vpc_id      = var.vpc_id
  }
}

resource "awscc_elasticloadbalancingv2_target_group" "web" {
  name        = "my-app-web-${substr(sha256(jsonencode(local.web_target_group)), 0, 8)}"
  port        = local.web_target_group.port
  protocol    = local.web_target_group.protocol
  target_type = local.web_target_group.target_type
  vpc_id      = local.web_target_group.vpc_id

  lifecycle {
    create_before_destroy = true
  }
}
```

~> **NOTE:** This does not help with `terraform apply -replace=...`, which replaces the resource without changing its arguments. The name stays the same, so the create collides.

## Related guides

- [Attaching IAM and resource policies](https://registry.terraform.io/providers/cdktn-io/awscc/latest/docs/guides/attaching-policies) uses `create_before_destroy` on managed policies, which is why they stay unnamed there.
- [Keeping data when Terraform destroys or replaces a resource](https://registry.terraform.io/providers/cdktn-io/awscc/latest/docs/guides/keeping-data)
