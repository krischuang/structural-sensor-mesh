output "cloud_run_url" {
  value = google_cloud_run_v2_service.ingest_service.uri
}

output "sql_instance_connection_name" {
  value = google_sql_database_instance.this.connection_name
}

output "service_account_email" {
  value = google_service_account.ingest_service.email
}
