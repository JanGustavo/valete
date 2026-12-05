//go:build !unix

package state

func (s *FileStore) withFileLock(fn func() error) error {
	return fn()
}
