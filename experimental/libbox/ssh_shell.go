package libbox

type ShellSession interface {
	MasterFD() int32
	// StderrFD returns a borrowed descriptor, or -1 for PTY sessions.
	StderrFD() int32
	Resize(rows int32, cols int32) error
	Signal(signal int32) error
	WaitExit() (int32, error)
	Close() error
}
