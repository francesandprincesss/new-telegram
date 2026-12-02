package auth

import (
	"context"
	"strings"
	"time"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Interceptor struct{ verifier TokenVerifier }

type expiringTokenVerifier interface {
	VerifyWithExpiry(string) (uuid.UUID, time.Time, error)
}

func NewInterceptor(verifier TokenVerifier) *Interceptor { return &Interceptor{verifier: verifier} }

func (i *Interceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if isPublic(info.FullMethod) {
			return handler(ctx, req)
		}
		authenticated, _, err := i.authenticate(ctx)
		if err != nil {
			return nil, err
		}
		return handler(authenticated, req)
	}
}

func (i *Interceptor) Stream() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if isPublic(info.FullMethod) {
			return handler(srv, stream)
		}
		ctx, expiry, err := i.authenticate(stream.Context())
		if err != nil {
			return err
		}
		if !expiry.IsZero() {
			deadlineCtx, cancel := context.WithDeadline(ctx, expiry)
			defer cancel()
			ctx = deadlineCtx
		}
		return handler(srv, &authenticatedStream{ServerStream: stream, ctx: ctx})
	}
}

func (i *Interceptor) authenticate(ctx context.Context) (context.Context, time.Time, error) {
	values := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(values) != 1 {
		return nil, time.Time{}, status.Error(codes.Unauthenticated, "authorization token is required")
	}
	parts := strings.Fields(values[0])
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return nil, time.Time{}, status.Error(codes.Unauthenticated, "invalid authorization header")
	}
	var userID uuid.UUID
	var expiry time.Time
	var err error
	if verifier, ok := i.verifier.(expiringTokenVerifier); ok {
		userID, expiry, err = verifier.VerifyWithExpiry(parts[1])
	} else {
		userID, err = i.verifier.Verify(parts[1])
	}
	if err != nil {
		return nil, time.Time{}, status.Error(codes.Unauthenticated, "invalid authorization token")
	}
	return session.WithUserID(ctx, userID), expiry, nil
}

func isPublic(method string) bool {
	return method == chatv1.AuthService_Register_FullMethodName || method == chatv1.AuthService_Login_FullMethodName
}

type authenticatedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authenticatedStream) Context() context.Context { return s.ctx }
