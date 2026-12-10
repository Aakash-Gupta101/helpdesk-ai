// Package testdb gives tests a real, empty Postgres database.
//
// Each test binary (one per Go package) gets its own fresh database, so
// packages can run in parallel without touching each other's data. Set
// TEST_DATABASE_URL to any database on the server (for example the one
// from docker compose); tests that need a database skip when it is unset.
package testdb

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Aakash-Gupta101/helpdesk-ai/migrations"
)

// url of this test binary's database; empty when TEST_DATABASE_URL is unset.
var testURL string

// Run is called from TestMain: it creates the database, runs the tests, then drops it.
func Run(m *testing.M) int {
	_ = godotenv.Load("../../.env") // tests run inside internal/<pkg>
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		return m.Run()
	}

	name, err := randomName()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testdb:", err)
		return 1
	}
	admin, err := open(base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testdb: connect:", err)
		return 1
	}
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		fmt.Fprintln(os.Stderr, "testdb: create database:", err)
		return 1
	}
	defer admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)")

	dbURL, err := withDatabase(base, name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testdb:", err)
		return 1
	}
	if err := migrations.Up(dbURL); err != nil {
		fmt.Fprintln(os.Stderr, "testdb: migrate:", err)
		return 1
	}
	testURL = dbURL
	return m.Run()
}

// Open returns an empty database (migrations already ran in Run). Every table is truncated, so
// each test starts clean. The test is skipped when no database is configured.
func Open(t *testing.T) *gorm.DB {
	t.Helper()
	if testURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database test")
	}
	db, err := open(testURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	var tables []string
	db.Raw(`SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'`).Scan(&tables)
	if len(tables) > 0 {
		if err := db.Exec("TRUNCATE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE").Error; err != nil {
			t.Fatalf("truncate: %v", err)
		}
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

func open(dsn string) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		TranslateError: true, // same settings as repository.Connect
		Logger:         logger.Default.LogMode(logger.Silent),
	})
}

func randomName() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "helpdesk_test_" + hex.EncodeToString(buf), nil
}

func withDatabase(dsn, name string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}
	u.Path = "/" + name
	return u.String(), nil
}
