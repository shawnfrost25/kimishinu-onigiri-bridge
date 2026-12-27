resource "aws_ecs_task_definition" "kimishinu-backend-td" {
  family                   = "kimishinu-${var.env}-backend"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  container_definitions = jsonencode([
    {
      name                   = "kimishinu-${var.env}-backend"
      image                  = "${local.registry}/kimishinu-${var.env}-backend:latest"
      essential              = true
      readonlyRootFilesystem = true
      command                = ["./kimishinu"]

      portMappings = [
        {
          name          = "backend-prom"
          containerPort = 2112
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]
    }
  ])
}

resource "aws_ecs_task_definition" "kimishinu-otel-td" {
  family                   = "kimishinu-${var.env}-otel"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  container_definitions = jsonencode([
    {
      name                   = "kimishinu-${var.env}-otel"
      image                  = "${local.registry}/kimishinu-${var.env}-otel:latest"
      essential              = true
      readonlyRootFilesystem = true
      command                = ["--config=/etc/otel/config.yaml"]

      portMappings = [
        {
          name          = "otel-otlp-http"
          containerPort = 4318
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]
    }
  ])
}
