package kept

func managedFolder() string { return "/etc/claude-code" }

// deviceSettings is empty: Linux has only the files.
func deviceSettings() (map[string]any, error) { return nil, nil }
