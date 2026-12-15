package update

import (
	"github.com/yetone/magpie/internal/testenv"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	testenv.NoTestLog()
	os.Exit(testenv.RunIn(m, func(string) { testenv.Offline() }))
}
