package backup

// SettingLists are the settings in a backup and those left out.
func SettingLists() (kept, left []string) { return keptSettings, leftSettings }

// Fill reads a backup into a fresh database.
var Fill = fill
