package runtime

import (
	"testing"

	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

func spec(cpu, memory int) entities.RuntimeSpec {
	return entities.RuntimeSpec{CPUMillis: cpu, MemoryMB: memory}
}

func Test_checkCeiling_Table(t *testing.T) {
	limits := Ceiling{MemoryBudgetMB: 1100, MaxCPUMillis: 1500}
	used := Budget{UsedMemoryMB: 800}
	cases := []struct {
		name               string
		current, requested entities.RuntimeSpec
		invalid            bool
	}{
		{"unchanged", spec(500, 256), spec(500, 256), false},
		{"double both", spec(500, 256), spec(1000, 512), false},
		{"cpu over double", spec(500, 256), spec(1001, 256), true},
		{"memory over double", spec(500, 256), spec(500, 513), true},
		{"unlimited cpu cannot be set", spec(0, 256), spec(200, 256), true},
		{"unlimited cpu with memory only", spec(0, 256), spec(0, 300), false},
		{"over max cpu", spec(1000, 256), spec(1501, 256), true},
		{"over budget", spec(500, 300), spec(500, 601), true},
		{"exactly budget", spec(500, 300), spec(500, 600), false},
		{"shrink", spec(500, 256), spec(100, 64), false},
		{"below minimum memory", spec(500, 256), spec(500, 16), true},
		{"remove cpu limit", spec(500, 256), spec(0, 256), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkCeiling(c.current, c.requested, used, limits)
			if c.invalid {
				require.ErrorIs(t, err, apperror.Invalid(""))
				return
			}
			require.NoError(t, err)
		})
	}
}

func Test_checkCeiling_ZeroLimitsMeanNoCheck(t *testing.T) {
	err := checkCeiling(spec(500, 256), spec(1000, 512), Budget{UsedMemoryMB: 99999}, Ceiling{})

	require.NoError(t, err)
}
