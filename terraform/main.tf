resource "random_password" "postgres_password" {
  length  = 24
  special = true
}

resource "google_sql_database_instance" "this" {
  name             = "sensormesh-${var.environment_name}"
  database_version = "POSTGRES_16"
  region           = var.region

  settings {
    tier = "db-f1-micro"

    ip_configuration {
      ipv4_enabled = false # private-IP only; see README "Limitations" for the VPC peering this still needs
      ssl_mode     = "ENCRYPTED_ONLY"
    }

    backup_configuration {
      enabled = true
    }
  }

  deletion_protection = true
}

resource "google_sql_database" "sensormesh" {
  name     = "sensormesh"
  instance = google_sql_database_instance.this.name
}

resource "google_sql_user" "ingest" {
  name     = "ingest"
  instance = google_sql_database_instance.this.name
  password = random_password.postgres_password.result
}

resource "google_secret_manager_secret" "database_url" {
  secret_id = "sensormesh-database-url-${var.environment_name}"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "database_url" {
  secret      = google_secret_manager_secret.database_url.id
  secret_data = "postgres://${google_sql_user.ingest.name}:${random_password.postgres_password.result}@${google_sql_database_instance.this.private_ip_address}:5432/${google_sql_database.sensormesh.name}?sslmode=require"
}

resource "google_service_account" "ingest_service" {
  account_id   = "sensormesh-ingest-${var.environment_name}"
  display_name = "ingest-service runtime identity"
}

# Scoped to this one secret, not a project-wide secretAccessor grant.
resource "google_secret_manager_secret_iam_member" "ingest_service_reads_db_url" {
  secret_id = google_secret_manager_secret.database_url.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.ingest_service.email}"
}

# Cloud SQL has no resource-level IAM binding in the provider; cloudsql.client
# can only be granted at the project level.
resource "google_project_iam_member" "ingest_service_cloudsql_client" {
  project = var.project_id
  role    = "roles/cloudsql.client"
  member  = "serviceAccount:${google_service_account.ingest_service.email}"
}

resource "google_cloud_run_v2_service" "ingest_service" {
  name     = "sensormesh-ingest-${var.environment_name}"
  location = var.region

  template {
    service_account = google_service_account.ingest_service.email

    containers {
      image = var.container_image
      ports {
        container_port = 9090
      }

      env {
        name = "DATABASE_URL"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.database_url.secret_id
            version = "latest"
          }
        }
      }

      env {
        name  = "GRPC_ADDR"
        value = ":9090"
      }
    }

    vpc_access {
      egress = "PRIVATE_RANGES_ONLY"
    }
  }
}
