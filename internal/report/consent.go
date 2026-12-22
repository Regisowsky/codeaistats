package report

// opted reports whether the advanced option is on for this computer. Only the exact value "true" turns it on.
func opted(option string) bool { return option == "true" }

// inForce is the rule of consent: projects and words are computed and sent only when both this computer and the account ask for
// them. The account can narrow the scope, never widen it.
func inForce(option, detail string) bool { return opted(option) && detail == "advanced" }
