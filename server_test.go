package main

import (
	"strings"
	"testing"
)

func setDBEnv(t *testing.T, host, port, user, password, name string) {
	t.Helper()
	t.Setenv("DB_HOST", host)
	t.Setenv("DB_PORT", port)
	t.Setenv("DB_USER", user)
	t.Setenv("DB_PASSWORD", password)
	t.Setenv("DB_NAME", name)
	t.Setenv("DB_SSLMODE", "")
}

func TestDatabaseURL(t *testing.T) {
	setDBEnv(t, "db", "5432", "auth", "p@ss word/#", "authdb")
	got, err := databaseURL()
	if err != nil {
		t.Fatal(err)
	}
	want := "postgres://auth:p%40ss%20word%2F%23@db:5432/authdb?sslmode=disable"
	if got != want {
		t.Fatalf("databaseURL() = %q\nwant            %q", got, want)
	}
}

func TestDatabaseURLReportsMissingVariables(t *testing.T) {
	setDBEnv(t, "localhost", "5432", "", "", "authdb")
	_, err := databaseURL()
	if err == nil || !strings.Contains(err.Error(), "DB_USER") || !strings.Contains(err.Error(), "DB_PASSWORD") {
		t.Fatalf("err = %v; want it to name DB_USER and DB_PASSWORD", err)
	}
}
