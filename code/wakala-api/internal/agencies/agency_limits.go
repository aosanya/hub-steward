package agencies

const (
	AttemptWindowSizeSetting            = "attempt_window_size"
	DaysKeptAfterMarkingSetting         = "days_kept_after_marking"
	DaysKeptAfterSendingUnmarkedSetting = "days_kept_after_sending_unmarked"
	WarningDaysSetting                  = "warning_days"
	DefaultAttemptWindowSize            = "100"
)

type AgencyLimit struct {
	Key     string
	Default string
}

var AgencyLimits = []AgencyLimit{
	{Key: AttemptWindowSizeSetting, Default: DefaultAttemptWindowSize},
	{Key: DaysKeptAfterMarkingSetting},
	{Key: DaysKeptAfterSendingUnmarkedSetting},
	{Key: WarningDaysSetting},
}

func AgencyLimitKeys() []string {
	keys := make([]string, len(AgencyLimits))
	for i, limit := range AgencyLimits {
		keys[i] = limit.Key
	}
	return keys
}
