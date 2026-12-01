package history_test

import (
	"testing"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/testutil"
)

func TestIntegerQuery(t *testing.T) {
	got, err := history.IntegerQuery(nil, 90)
	if err != nil || got != 90 {
		t.Fatalf("missing: %d %v", got, err)
	}
	got, err = history.IntegerQuery(testutil.Ptr("10"), 90)
	if err != nil || got != 10 {
		t.Fatalf("ten: %d %v", got, err)
	}
	_, err = history.IntegerQuery(testutil.Ptr("1;SELECT"), 90)
	if appError, ok := apperr.As(err); !ok || appError.Message != history.MessagePaginationIntegers {
		t.Fatalf("got %v", err)
	}
	_, err = history.IntegerQuery(testutil.Ptr("1.5"), 90)
	if appError, ok := apperr.As(err); !ok || appError.Message != history.MessagePaginationIntegers {
		t.Fatalf("got %v", err)
	}
}
