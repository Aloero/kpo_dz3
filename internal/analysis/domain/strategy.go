package domain

type BuildStrategy interface {
	ID() string
	Analyze([]byte) Result
}
