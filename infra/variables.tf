variable "region" {
  type        = string
  description = "The region where the instances are going to be located"
}

variable "author" {
  type        = string
  description = "The author of the AWS credentials"
}

variable "env" {
  type        = string
  description = "Choose between 'prod' or 'staging'"
}
