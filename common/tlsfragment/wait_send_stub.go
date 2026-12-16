//go:build !linux

package tf

func (c *Conn) waitForSend() error {
	return nil
}
