package atomicfile

import (
	"errors"
	"syscall"
)

const errorSharingViolation = syscall.Errno(32)

// busy reconnaît un fichier tenu un instant par un autre programme.
func busy(err error) bool {
	return errors.Is(err, errorSharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
