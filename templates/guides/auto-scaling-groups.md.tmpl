---
subcategory: ""
layout: "aws"
page_title: "Updating Auto Scaling groups and launch templates"
description: |-
  How to update groups in place, roll out a new launch template and combine groups with scheduled actions.
---

# Updating Auto Scaling groups and launch templates

This guide shows how to change an Auto Scaling group that is in use: its settings, its launch template, and its size when something other than Terraform also changes the size.

## Use a provider version that can update groups

With `hashicorp/awscc` (seen with 1.111.0), every in-place update of `awscc_autoscaling_auto_scaling_group` fails. Create and delete work.

```
Setting SuspendedProcesses is currently not available.. ErrorCode: InvalidRequest
```

`cdktn-io/awscc` carries a fix since version 1.112.0. The cause is in the AWS handler, see [issue 3440](https://github.com/hashicorp/terraform-provider-awscc/issues/3440). You do not have to change your configuration, only the provider version.

## Roll out a new launch template

A change of the launch template does not reach the running instances by itself:

- The plan shows the old value of `latest_version_number` when the template changes. A group that refers to it gets the new version one apply later.
- An update of the group through Cloud Control does not start an instance refresh. Only new instances use the new version.

To replace the instances in the same apply, add a `cfncompat_autoscaling_update_policy` from the [`cdktn-io/cfncompat`](https://registry.terraform.io/providers/cdktn-io/cfncompat/latest/docs/resources/autoscaling_update_policy) provider (0.4.0 or later). It runs an instance refresh, waits for it, and rolls back if it fails.

```terraform
terraform {
  required_providers {
    awscc = {
      source  = "cdktn-io/awscc"
      version = "~> 1.112"
    }
    cfncompat = {
      source  = "cdktn-io/cfncompat"
      version = "~> 0.4"
    }
  }
}

provider "awscc" {
  region = "us-east-1"
}

provider "cfncompat" {
  region = "us-east-1"
}

variable "subnet_ids" {
  type = list(string)
}

data "cfncompat_ssm_parameter_value" "ami" {
  name       = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64"
  value_type = "AWS::EC2::Image::Id"
}

resource "awscc_ec2_launch_template" "web" {
  launch_template_data = {
    image_id      = data.cfncompat_ssm_parameter_value.ami.value
    instance_type = "t4g.small"
  }
}

resource "awscc_autoscaling_auto_scaling_group" "web" {
  min_size            = "2"
  max_size            = "6"
  vpc_zone_identifier = var.subnet_ids
  launch_template = {
    launch_template_id = awscc_ec2_launch_template.web.launch_template_id
    version            = awscc_ec2_launch_template.web.latest_version_number
  }

  lifecycle {
    # The update policy below switches the template.
    ignore_changes = [launch_template]
  }
}

resource "cfncompat_autoscaling_update_policy" "web" {
  auto_scaling_group_name = awscc_autoscaling_auto_scaling_group.web.auto_scaling_group_name

  launch_template = {
    launch_template_id = awscc_ec2_launch_template.web.launch_template_id
  }

  # Hash the template data. latest_version_number does not change in the plan.
  triggers = {
    launch_template = sha256(jsonencode([
      awscc_ec2_launch_template.web.launch_template_id,
      awscc_ec2_launch_template.web.launch_template_data,
    ]))
  }

  rolling_update = {
    max_batch_size           = 1
    min_instances_in_service = 1
  }
}
```

~> **NOTE:** Creating the update policy does not roll the group. If you add it to a group that is already deployed, apply it first and change the launch template in a later apply.

Give everything that must wait for the new instances a `depends_on` on the update policy:

```terraform
output "group_name" {
  value      = awscc_autoscaling_auto_scaling_group.web.auto_scaling_group_name
  depends_on = [cfncompat_autoscaling_update_policy.web]
}
```

## AMI ids from Parameter Store

Do not write `image_id = "resolve:ssm:..."` in a template that you roll out this way. Auto Scaling [cannot roll back](https://docs.aws.amazon.com/autoscaling/ec2/userguide/instance-refresh-rollback.html) to such a template. Read the AMI id with a data source, as above. The id then also shows in the plan, and a new AMI triggers the roll.

## Groups with scheduled actions

A scheduled action changes the minimum, maximum or desired size of the group. The next apply would set the size back to the values in your configuration. Ignore the size arguments:

```terraform
resource "awscc_autoscaling_auto_scaling_group" "batch" {
  min_size            = "0"
  max_size            = "4"
  vpc_zone_identifier = var.subnet_ids
  launch_template = {
    launch_template_id = awscc_ec2_launch_template.web.launch_template_id
    version            = awscc_ec2_launch_template.web.latest_version_number
  }

  lifecycle {
    ignore_changes = [min_size, max_size, desired_capacity]
  }
}

resource "awscc_autoscaling_scheduled_action" "evening" {
  auto_scaling_group_name = awscc_autoscaling_auto_scaling_group.batch.auto_scaling_group_name
  recurrence              = "0 20 * * *"
  min_size                = 2
  max_size                = 8
}
```

Terraform then uses the sizes only when it creates the group. A later edit of them in the configuration has no effect.
