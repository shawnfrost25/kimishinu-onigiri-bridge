resource "aws_ecs_cluster" "kimishinu-cluster" {
  name = "kimishinu-${var.env}-cluster"

  setting {
    name  = "containerInsights"
    value = "disabled"
  }

  configuration {
    execute_command_configuration {
      logging = "NONE"
    }
  }
}
