package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	appointmentpb "appointment-service/api/proto"
	"appointment-service/config"
	"appointment-service/internal/adapters/cache"
	"appointment-service/internal/adapters/handlers"
	"appointment-service/internal/adapters/messaging"
	"appointment-service/internal/adapters/repositories"
	"appointment-service/internal/core/services"
	"appointment-service/internal/telemetry"

	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	cfg := config.LoadConfig()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	teleProvider, err := telemetry.NewProvider(telemetry.Config{
		ServiceName:    "appointment-service",
		ServiceVersion: "1.0.0",
		Environment:    cfg.Environment,
		JaegerEndpoint: cfg.JaegerEndpoint,
		SampleRate:     cfg.SampleRate,
	})
	if err != nil {
		log.Fatalf("Failed to initialize telemetry: %v", err)
	}
	defer teleProvider.Shutdown(context.Background())

	// Setup database
	db, err := config.SetupDatabase(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize schema
	if err := repositories.InitDB(db); err != nil {
		log.Fatalf("Failed to initialize database schema: %v", err)
	}

	// Setup Redis
	redisClient := cache.NewRedisClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer redisClient.Close()

	// Test Redis connection
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Printf("Warning: Redis connection failed: %v", err)
	}

	redisLock := cache.NewRedisLock(redisClient)

	// Setup Kafka
	var publisher *messaging.KafkaPublisher
	if cfg.KafkaEnabled {
		if err := messaging.EnsureTopicExists(cfg.KafkaBrokers, cfg.KafkaTopic, 3, 1); err != nil {
			log.Printf("Warning: Failed to ensure Kafka topic: %v", err)
		}

		publisher, err = messaging.NewKafkaPublisher(cfg.KafkaBrokers, cfg.KafkaTopic)
		if err != nil {
			log.Fatalf("Failed to create Kafka publisher: %v", err)
		}
		defer publisher.Close()
	} else {

		publisher = &messaging.KafkaPublisher{}
	}

	// Setup repository
	repo := repositories.NewPostgresRepository(db)

	// Setup service
	svc := services.NewAppointmentService(repo, redisLock, publisher, teleProvider.Tracer())

	// Setup gRPC server
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(config.TelemetryInterceptor(teleProvider.Tracer())),
	)

	server := handlers.NewGRPCServer(svc)
	appointmentpb.RegisterAppointmentServiceServer(grpcServer, server)

	reflection.Register(grpcServer)

	// Start listening
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.Port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// Graceful shutdown handling
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh

		log.Println("Shutting down...")
		cancel()

		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()

		done := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(done)
		}()

		select {
		case <-done:
			log.Println("gRPC server stopped")
		case <-stopCtx.Done():
			log.Println("Timeout reached, forcing shutdown")
			grpcServer.Stop()
		}
	}()

	log.Printf("Starting appointment service on port %s", cfg.Port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
