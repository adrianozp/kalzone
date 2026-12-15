package entities_test

import (
	"strings"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/stretchr/testify/require"
)

func Test_ClipHealthLog_KeepsLastThreeClipped(t *testing.T) {
	lines := []string{}
	for _, c := range "abcde" {
		lines = append(lines, strings.Repeat(string(c), 600))
	}
	clipped := entities.ClipHealthLog(lines)
	require.Equal(t, []string{strings.Repeat("c", 500), strings.Repeat("d", 500), strings.Repeat("e", 500)}, clipped)
}

func Test_ClipHealthLog_EmptyStaysEmpty(t *testing.T) {
	require.Empty(t, entities.ClipHealthLog(nil))
}

func Test_AStatusIsStaleAfterAMinute(t *testing.T) {
	now := time.Now()
	s := entities.RuntimeStatus{ObservedAt: now.Add(-61 * time.Second)}

	require.True(t, s.Stale(now))
	require.False(t, entities.RuntimeStatus{ObservedAt: now.Add(-30 * time.Second)}.Stale(now))
}

func Test_WorkloadName_JoinsServiceAndEnvironment(t *testing.T) {
	require.Equal(t, "api-prod", entities.WorkloadName("api", "prod"))
}
