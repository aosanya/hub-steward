package agencies

import "wakalaserver/internal/standing"

type SettingKind int

const (
	WholeNumber SettingKind = iota
	Text
	DocPath
	Percent
	ConceptTotals
)

const (
	AttemptWindowSizeSetting            = "attempt_window_size"
	DaysKeptAfterMarkingSetting         = "days_kept_after_marking"
	DaysKeptAfterSendingUnmarkedSetting = "days_kept_after_sending_unmarked"
	WarningDaysSetting                  = "warning_days"
	ExportMinutesBetweenSetting         = "export_minutes_between"
	InvitedSeatKindSetting              = "invited_seat_kind"
	DefaultAttemptWindowSize            = "100"
)

type AgencyLimit struct {
	Key     string
	Default string
	Kind    SettingKind
}

var AgencyLimits = []AgencyLimit{
	{Key: AttemptWindowSizeSetting, Default: DefaultAttemptWindowSize},
	{Key: DaysKeptAfterMarkingSetting},
	{Key: DaysKeptAfterSendingUnmarkedSetting},
	{Key: WarningDaysSetting},
	{Key: ExportMinutesBetweenSetting},
	{Key: InvitedSeatKindSetting, Kind: Text},
	{Key: FileExpiryWorkFormSetting, Kind: Text},
	{Key: FileExpirySentPathSetting, Kind: DocPath},
	{Key: FileExpiryMarkFormSetting, Kind: Text},
	{Key: FileExpiryMarkedPathSetting, Kind: DocPath},
	{Key: FileExpiryExportRouteSetting, Kind: Text},
	{Key: FileExpiryWorkNamePathSetting, Kind: DocPath},
	{Key: standing.DefaultPercentSetting, Kind: Percent},
	{Key: standing.DefaultTotalsSetting, Kind: ConceptTotals},
	{Key: standing.DefaultRoundSetting},
}

func AgencyLimitKeys() []string {
	keys := make([]string, len(AgencyLimits))
	for i, limit := range AgencyLimits {
		keys[i] = limit.Key
	}
	return keys
}
