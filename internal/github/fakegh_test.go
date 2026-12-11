package github

import (
	"testing"

	"github.com/gkzz/vee/internal/testutil"
)

func TestMain(m *testing.M) {
	testutil.RunWithFakeGH(m)
}
