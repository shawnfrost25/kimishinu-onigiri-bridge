resource "aws_service_discovery_http_namespace" "kimishinu-sd" {
  name = "kimishinu-${var.env}-sd"

}

resource "aws_ecs_service" "kimishinu-backend-service" {
  name            = "kimishinu-${var.env}-backend-service"
  cluster         = aws_ecs_cluster.kimishinu-cluster.id
  task_definition = data.aws_ecs_task_definition.kimishinu-backend-td.arn
  desired_count   = 1


  launch_type = "FARGATE"

  network_configuration {
    subnets          = var.subnets_ids
    security_groups  = [var.backend_security_group]
    assign_public_ip = true
  }

  service_connect_configuration {
    namespace = aws_service_discovery_http_namespace.kimishinu-sd.arn
    enabled   = true

    service {
      port_name      = "backend-prom"
      discovery_name = "kimishinu-metrics"
      client_alias {
        dns_name = "kimishinu-metrics"
        port     = 2112
      }
    }
  }
}

resource "aws_ecs_service" "kimishinu-otel-service" {
  name            = "kimishinu-${var.env}-otel-service"
  cluster         = aws_ecs_cluster.kimishinu-cluster.id
  task_definition = aws_ecs_task_definition.kimishinu-otel-td.arn
  desired_count   = 1

  launch_type = "EC2"

  network_configuration {
    subnets          = var.subnets_ids
    security_groups  = [var.otel_security_group]
    assign_public_ip = true
  }

  service_connect_configuration {
    namespace = aws_service_discovery_http_namespace.kimishinu-sd.arn
    enabled   = true

    service {
      port_name      = "otel-otlp-http"
      discovery_name = "kimishinu-otel"
      client_alias {
        dns_name = "kimishinu-otel"
        port     = 4318
      }
    }
  }
}
