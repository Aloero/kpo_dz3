package domain

type GoApplication struct{}

func (GoApplication) ID() string { return "go_application" }

func (GoApplication) Analyze(b []byte) Result { return inspectZIP(b, true) }
