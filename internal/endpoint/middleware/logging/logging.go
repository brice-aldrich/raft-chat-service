package logging

import (
	"context"
	"raft-chat-service/internal/errs"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func New(logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		// Normally you would include metadata like a CID, Span ID, user-agent, etc
		logger.Info("Incoming request.", zap.String("method", info.FullMethod))

		resp, err := handler(ctx, req)
		if err != nil {
			switch status.Code(err) {
			case codes.InvalidArgument:
				logger.Debug("Request contained invalid argument.", zap.String("message", err.Error()))
			default:
				logger.Error("Failed to process request.", zap.Error(err))
			}

			return nil, errs.Sanitize(err)
		} else {
			logger.Info("Sucessfully handled request.", zap.String("method", info.FullMethod))
		}

		return resp, nil
	}
}
