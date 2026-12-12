package interceptors

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type stubVerifier struct{}

func (stubVerifier) Verify(_ context.Context, token string) (userID, sessionID int64, err error) {
	if token != "good" {
		return 0, 0, errors.New("bad token")
	}

	return 42, 7, nil
}

func identityHandler(ctx context.Context, _ any) (any, error) {
	id, _ := IdentityFromContext(ctx)
	return id, nil
}

func TestAuthInterceptor(t *testing.T) {
	intercept := UnaryServerAuthInterceptor(stubVerifier{}, "/svc/Public")

	for _, tc := range []struct {
		name, method, header string
		wantCode             codes.Code
		wantID               Identity
	}{
		{"public method", "/svc/Public", "", codes.OK, Identity{}},
		{"health check", grpc_health_v1.Health_Check_FullMethodName, "", codes.OK, Identity{}},
		{"no header", "/svc/Private", "", codes.Unauthenticated, Identity{}},
		{"not bearer", "/svc/Private", "Basic good", codes.Unauthenticated, Identity{}},
		{"bad token", "/svc/Private", "Bearer bad", codes.Unauthenticated, Identity{}},
		{"good token", "/svc/Private", "Bearer good", codes.OK, Identity{UserID: 42, SessionID: 7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.header != "" {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", tc.header))
			}

			resp, err := intercept(ctx, nil, &grpc.UnaryServerInfo{FullMethod: tc.method}, identityHandler)
			if code := status.Code(err); code != tc.wantCode {
				t.Fatalf("code = %v, want %v", code, tc.wantCode)
			}
			if err == nil && resp.(Identity) != tc.wantID { //nolint:forcetypeassert // handler returns Identity
				t.Fatalf("identity = %+v, want %+v", resp, tc.wantID)
			}
		})
	}
}
