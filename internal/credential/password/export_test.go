package password

func UseBreach(b *Breach) func() {
	previous := breachSource
	breachSource = func() *Breach { return b }
	return func() { breachSource = previous }
}
