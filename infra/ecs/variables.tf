variable "backend_security_group" {
  type        = string
  description = "The backend security group for ecs instances"
}

variable "otel_security_group" {
  type        = string
  description = "The otel security group for ecs instances"
}

variable "subnets_ids" {
  type        = list(string)
  description = "The subnet IDs for the ecs instances"
}

variable "env" {
  type        = string
  description = "The environemnt for the ecs instances (staging/prod)"
}
