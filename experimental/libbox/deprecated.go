package libbox

type DeprecatedNote struct {
	Name              string
	Description       string
	DeprecatedVersion string
	ScheduledVersion  string
	EnvName           string
	MigrationLink     string
	Impending         bool
	Message           string
	MessageWithLink   string
}
