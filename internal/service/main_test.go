package service

import (
	"os"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/auth"
)

func TestMain(m *testing.M) {
	auth.LowerCostForTests()
	os.Exit(m.Run())
}
