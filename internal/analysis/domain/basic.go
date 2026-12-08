package domain

type Basic struct{}

func (Basic) ID() string { return "basic" }

func (Basic) Analyze(b []byte) Result {
	if len(b) == 0 {
		return Result{false, []string{"File is empty"}}
	}
	return Result{true, []string{"File is not empty"}}
}
