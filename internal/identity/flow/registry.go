package flow

func factors() []Factor {
	return []Factor{
		socialFactor{},
		emailFactor{},
		passwordFactor{},
		passkeyFactor{},
		totpFactor{},
		recoveryFactor{},
	}
}
