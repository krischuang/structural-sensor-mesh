variable "project_id" {
  description = "GCP project ID. Not a real project; this module has never been applied."
  type        = string
  default     = "structural-sensor-mesh-dev"
}

variable "region" {
  type    = string
  default = "australia-southeast1"
}

variable "environment_name" {
  type    = string
  default = "dev"
}

variable "container_image" {
  description = "Container image for ingest-service, e.g. a GCR/Artifact Registry tag."
  type        = string
  default     = "gcr.io/structural-sensor-mesh-dev/ingest-service:latest"
}
