package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/config"
	"raft-chat-service/internal/database"
	"raft-chat-service/internal/database/connection"
	"raft-chat-service/internal/endpoint"
	"raft-chat-service/internal/endpoint/middleware/logging"
	"syscall"
	"time"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/recovery"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func main() {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())

	cfg, err := config.Parse()
	if err != nil {
		log.Fatal("Failed to load configuration: ", err)
	}

	loggerCfg := zap.NewProductionConfig()
	loggerCfg.Level = zap.NewAtomicLevelAt(cfg.ZapLogLevel)
	logger, err := loggerCfg.Build()
	if err != nil {
		log.Fatal("Failed to setup service logger: ", err)
	}

	defer func() {
		_ = logger.Sync()
	}()

	dbConn, err := connection.NewSQLite(ctx)
	if err != nil {
		logger.Fatal("Failed to setup database connection.", zap.Error(err))
	}

	dbOps := database.New(dbConn)
	endpoint := endpoint.New(dbOps)

	grpcConn, err := net.Listen("tcp", fmt.Sprintf("%s:%d", cfg.ListenAddress, cfg.GRPCPort))
	if err != nil {
		logger.Fatal("Failed to create listener for grpc", zap.Error(err))
	}

	recoveryHandler := func(p any) error {
		logger.Error("recovered from panic", zap.Any("panic", p))
		return status.Errorf(codes.Internal, "internal server error")
	}

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			logging.New(logger),
			recovery.UnaryServerInterceptor(recovery.WithRecoveryHandler(recoveryHandler)),
		),
	)

	gwMux := runtime.NewServeMux()
	chat.RegisterChatServer(grpcServer, endpoint)

	if err := chat.RegisterChatHandlerServer(ctx, gwMux, endpoint); err != nil {
		logger.Fatal("Failed to register chat gateway handler", zap.Error(err))
	}

	go func() {
		logger.Info("gRPC server listening", zap.String("addr", grpcConn.Addr().String()))
		if err := grpcServer.Serve(grpcConn); err != nil {
			logger.Fatal("gRPC server failed", zap.Error(err))
		}
	}()

	httpServer := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", cfg.ListenAddress, cfg.HTTPPort),
		Handler: gwMux,
	}

	go func() {
		logger.Info("HTTP gateway listening", zap.String("addr", httpServer.Addr))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("HTTP gateway failed", zap.Error(err))
		}
	}()

	<-quit
	logger.Info("Shutting down servers...")
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	grpcServer.GracefulStop()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
	}

	if err := dbConn.Close(); err != nil {
		logger.Error("Failed to close database connection", zap.Error(err))
	}

	logger.Info("Servers stopped")
}
