package loop

import (
	"testing"

	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// The ceiling the operator configured reaches the service that enforces it.
func TestNewServiceKeepsTheConfiguredActionCeiling(t *testing.T) {
	svc := NewService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, karakuriquota.Deps{}, nil, nil, 0, 3, 0)
	impl, ok := svc.(*serviceImpl)
	if !ok {
		t.Fatalf("NewService returned %T, want *serviceImpl", svc)
	}
	if impl.maxParallelActions != 3 {
		t.Errorf("maxParallelActions = %d, want the configured 3", impl.maxParallelActions)
	}
}
