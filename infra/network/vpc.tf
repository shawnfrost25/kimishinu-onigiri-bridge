locals {
  kimishinu_subnets = {
    a = {
      cidr = "10.0.1.0/24"
      az   = "${var.region}a"
    }
    b = {
      cidr = "10.0.2.0/24"
      az   = "${var.region}b"
    }
  }
}

resource "aws_vpc" "kimishinu-vpc" {
  cidr_block = "10.0.0.0/16"

  enable_dns_hostnames = true
  enable_dns_support   = true

  tags = {
    Name = "kimishinu-${var.env}-vpc"
  }
}

data "aws_availability_zones" "kimishinu-az" {
  state = "available"
}

resource "aws_subnet" "kimishinu-subnet" {
  for_each          = local.kimishinu_subnets
  vpc_id            = aws_vpc.kimishinu-vpc.id
  cidr_block        = each.value.cidr
  availability_zone = each.value.az

  tags = {
    Name = "kimishinu-${var.env}-${each.key}-subnet"
  }
}
