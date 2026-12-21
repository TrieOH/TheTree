package names

import (
	"strings"
	"testing"

	"wspr/errs"

	"github.com/stretchr/testify/require"
)

func TestFormat(t *testing.T) {
	for _, ok := range []string{"ab", "sophia", "my-app_2", "0x", strings.Repeat("a", 39)} {
		require.NoError(t, CheckHandle(ok), ok)
		require.NoError(t, CheckSlug(ok), ok)
	}
	for _, bad := range []string{
		"", "a", "-ab", "ab-", "Sophia", "a/b", "a b", "a.b", "..", "ab\n", "café", strings.Repeat("a", 40),
	} {
		require.ErrorIs(t, CheckHandle(bad), errs.ErrInvalidHandle, "%q", bad)
		require.ErrorIs(t, CheckSlug(bad), errs.ErrInvalidSlug, "%q", bad)
	}
}

func TestReservedWordsAreOnlyForHandles(t *testing.T) {
	require.ErrorIs(t, CheckHandle("admin"), errs.ErrHandleReserved)
	require.NoError(t, CheckSlug("admin"))
}
