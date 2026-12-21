//go:build !js && !wasip1

package govba

import "syscall"

// recoveryTempOpenNonblockFlag prevents a raced FIFO replacement from
// blocking the portable Unix-style cleanup path while it inspects identity.
const recoveryTempOpenNonblockFlag = syscall.O_NONBLOCK
