package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aky/aky_agent/gen/agent"
	"github.com/aky/aky_agent/internal/api/http/router"
	"github.com/aky/aky_agent/internal/app"
	"github.com/aky/aky_agent/internal/config"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
)

func main() {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatalf("failed to load .env: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	a := app.New(cfg)
	defer func() {
		if err := a.Close(); err != nil {
			log.Printf("app close error: %v", err)
		}
	}()

	// Context for graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// 1. Setup HTTP Server
	r := router.New(a)
	httpSrv := &http.Server{
		Addr:    ":" + cfg.Server.Port,
		Handler: r,
	}

	// 2. Setup gRPC Server
	grpcSrv := grpc.NewServer()
	agent.RegisterAgentServiceServer(grpcSrv, a.GRPCAgentHandler)

	// Start HTTP server
	go func() {
		log.Printf("HTTP server starting on :%s", cfg.Server.Port)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server failed: %v", err)
		}
	}()

	// Start gRPC server
	go func() {
		lis, err := net.Listen("tcp", ":"+cfg.Server.GRPCPort)
		if err != nil {
			log.Fatalf("failed to listen for gRPC: %v", err)
		}
		log.Printf("gRPC server starting on :%s", cfg.Server.GRPCPort)
		if err := grpcSrv.Serve(lis); err != nil {
			log.Printf("gRPC server failed: %v", err)
		}
	}()

	// Wait for interruption
	<-ctx.Done()
	log.Println("shutting down gracefully...")

	// Shutdown HTTP
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	}

	// Shutdown gRPC
	grpcSrv.GracefulStop()

	log.Println("servers stopped")
}
