variable "env" {
  type        = string
  description = "The environemnt for non_ecs instances (staging/prod)"
}

variable "db_security_group" {
  type        = string
  description = "The security group for non_ecs instances"
}

variable "subnet_ids" {
  type        = list(string)
  description = "The subnet IDs for non_ecs instances"
}
