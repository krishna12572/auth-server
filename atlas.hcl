# Atlas reads the same DB_* variables as the server (the Makefile exports .env).
locals {
  db_url = "postgres://${getenv("DB_USER")}:${getenv("DB_PASSWORD")}@${getenv("DB_HOST")}:${getenv("DB_PORT")}/${getenv("DB_NAME")}?sslmode=disable"
}

env "local" {
  # Desired schema: read directly from the Ent schema package.
  src = "ent://ent/schema"
  url = local.db_url
  # Throwaway database Atlas uses to compute diffs (started in Docker).
  dev = "docker://postgres/16/dev?search_path=public"
  migration {
    dir = "file://migrations"
  }
}
