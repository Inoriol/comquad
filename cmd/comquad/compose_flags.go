package main

func resolveComposeProjectName() string {
	if composeProjectName != "" {
		return composeProjectName
	}
	return projectName
}

func resolveProfiles() []string {
	if len(composeProfiles) > 0 {
		return composeProfiles
	}
	return profiles
}
