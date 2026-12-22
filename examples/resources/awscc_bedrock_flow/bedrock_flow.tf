resource "awscc_bedrock_flow" "example" {
  name               = "example"
  description        = "Summarizes a document"
  execution_role_arn = "arn:aws:iam::123456789012:role/BedrockFlowRole"

  definition = jsonencode({
    Nodes = [
      {
        Name          = "Start"
        Type          = "Input"
        Configuration = { Input = {} }
        Outputs       = [{ Name = "document", Type = "String" }]
      },
      {
        Name = "Summarize"
        Type = "Prompt"
        Configuration = {
          Prompt = {
            SourceConfiguration = {
              Inline = {
                ModelId      = "amazon.nova-lite-v1:0"
                TemplateType = "TEXT"
                TemplateConfiguration = {
                  Text = {
                    Text           = "Summarize: {{text}}"
                    InputVariables = [{ Name = "text" }]
                  }
                }
              }
            }
          }
        }
        Inputs  = [{ Name = "text", Type = "String", Expression = "$.data" }]
        Outputs = [{ Name = "modelCompletion", Type = "String" }]
      },
      {
        Name          = "End"
        Type          = "Output"
        Configuration = { Output = {} }
        Inputs        = [{ Name = "document", Type = "String", Expression = "$.data" }]
      }
    ]
    Connections = [
      {
        Name          = "StartToSummarize"
        Type          = "Data"
        Source        = "Start"
        Target        = "Summarize"
        Configuration = { Data = { SourceOutput = "document", TargetInput = "text" } }
      },
      {
        Name          = "SummarizeToEnd"
        Type          = "Data"
        Source        = "Summarize"
        Target        = "End"
        Configuration = { Data = { SourceOutput = "modelCompletion", TargetInput = "document" } }
      }
    ]
  })
}
