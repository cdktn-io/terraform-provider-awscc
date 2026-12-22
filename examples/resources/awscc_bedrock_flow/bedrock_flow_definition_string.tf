resource "awscc_bedrock_flow" "example" {
  name               = "example"
  execution_role_arn = "arn:aws:iam::123456789012:role/BedrockFlowRole"

  definition_string = <<-EOT
    {
      "Nodes": [
        {
          "Name": "Start",
          "Type": "Input",
          "Configuration": { "Input": {} },
          "Outputs": [{ "Name": "document", "Type": "String" }]
        },
        {
          "Name": "Answer",
          "Type": "Prompt",
          "Configuration": {
            "Prompt": { "SourceConfiguration": { "Resource": { "PromptArn": "$${prompt_arn}" } } }
          },
          "Inputs": [{ "Name": "question", "Type": "String", "Expression": "$.data" }],
          "Outputs": [{ "Name": "modelCompletion", "Type": "String" }]
        },
        {
          "Name": "End",
          "Type": "Output",
          "Configuration": { "Output": {} },
          "Inputs": [{ "Name": "document", "Type": "String", "Expression": "$.data" }]
        }
      ],
      "Connections": [
        {
          "Name": "StartToAnswer",
          "Type": "Data",
          "Source": "Start",
          "Target": "Answer",
          "Configuration": { "Data": { "SourceOutput": "document", "TargetInput": "question" } }
        },
        {
          "Name": "AnswerToEnd",
          "Type": "Data",
          "Source": "Answer",
          "Target": "End",
          "Configuration": { "Data": { "SourceOutput": "modelCompletion", "TargetInput": "document" } }
        }
      ]
    }
  EOT

  definition_substitutions = {
    prompt_arn = "arn:aws:bedrock:us-east-1:123456789012:prompt/ABCDEFGHIJ:1"
  }
}
