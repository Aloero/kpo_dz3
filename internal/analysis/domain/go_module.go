package domain

type GoModule struct{}

func (GoModule) ID() string { return "go_module" }

func (GoModule) Analyze(b []byte) Result { return inspectZIP(b, false) }
