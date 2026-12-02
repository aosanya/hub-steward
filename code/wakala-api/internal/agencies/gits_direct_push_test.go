package agencies

import (
	"reflect"
	"testing"
)

func TestDirectPushFromEnvSplitsTrimsAndSkipsEmpty(t *testing.T) {
	cases := map[string][]string{
		"":                           nil,
		"penpapertablet":             {"penpapertablet"},
		" penpapertablet , harvest ": {"penpapertablet", "harvest"},
		",,a,,":                      {"a"},
	}
	for value, want := range cases {
		got := directPushFromEnv(func(string) string { return value })
		if !reflect.DeepEqual(got, want) {
			t.Errorf("directPushFromEnv(%q) = %v, want %v", value, got, want)
		}
	}
}
