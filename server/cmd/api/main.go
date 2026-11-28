// textile-erp-api : serveur API du Mini-ERP Textile Loi 72.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/api"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/config"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/belloumi79/Mini-ERP-textile/server/migrations"
	"github.com/gin-gonic/gin"
)

var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration: %v", err)
	}
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	var mfs fs.FS = migrations.FS
	if cfg.MigrationsDir != "" {
		mfs = db.DirFS(cfg.MigrationsDir)
	}
	applied, err := db.Migrate(ctx, pool, mfs)
	if err != nil {
		log.Fatalf("migrations: %v", err)
	}
	for _, m := range applied {
		log.Printf("migration appliquée: %s", m)
	}
	if created, err := api.EnsureAdmin(ctx, pool, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		log.Fatal(err)
	} else if created {
		log.Printf("administrateur initial créé: %s (changez le mot de passe)", cfg.AdminUsername)
	}

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	srv := api.New(pool, auth.Issuer{Secret: cfg.JWTSecret, TTL: cfg.AccessTTL}, cfg.RefreshTTL, cfg.AllowedOrigins)
	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("textile-erp-api %s à l'écoute sur :%s/api/v1", version, cfg.Port)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(sctx)
	log.Println("arrêt propre")
}
