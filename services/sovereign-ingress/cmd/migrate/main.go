package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/config"
)

func main() {
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	cfg := config.Load()
	if err := cfg.ValidateMigrate(); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatalf("set goose dialect: %v", err)
	}

	switch cmd {
	case "up":
		if err := goose.Up(db, cfg.MigrationsDir); err != nil {
			log.Fatalf("goose up: %v", err)
		}
	case "down":
		if err := goose.Down(db, cfg.MigrationsDir); err != nil {
			log.Fatalf("goose down: %v", err)
		}
	case "status":
		if err := goose.Status(db, cfg.MigrationsDir); err != nil {
			log.Fatalf("goose status: %v", err)
		}
	default:
		log.Fatalf("unknown command %q (use up, down, status)", cmd)
	}

	fmt.Printf("goose %s complete\n", cmd)
}
