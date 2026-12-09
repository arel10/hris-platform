package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"hris/internal/audit"
	"hris/internal/config"
	"hris/internal/security"
	"hris/internal/security/rotate"
	"hris/internal/store"
)

func main() {
	dryRun := flag.Bool("dry-run", true, "pratinjau tanpa menulis perubahan ke database (default true; set --dry-run=false untuk eksekusi)")
	batchSize := flag.Int("batch-size", 200, "jumlah baris per batch transaksi")
	flag.Parse()

	if err := run(*dryRun, *batchSize); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(dryRun bool, batchSize int) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cipher, err := security.NewCipherWithBlindKey(cfg.EncryptionKeys, cfg.EncryptionCurrent, cfg.BlindIndexKey)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	pool, err := store.ConnectWithPool(ctx, cfg.DatabaseURL, 1, 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	stats, err := rotate.Run(ctx, pool, cipher, audit.NewLogger(), rotate.Options{
		DryRun:    dryRun,
		BatchSize: batchSize,
	})
	if err != nil {
		return err
	}
	out, _ := json.MarshalIndent(stats, "", "  ")
	fmt.Println(string(out))
	return nil
}
