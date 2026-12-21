//go:build js || wasip1

package govba

// The js/wasip1 syscall packages do not expose O_NONBLOCK. Their filesystem
// adapters do not provide the Unix FIFO open contract this guard protects.
const recoveryTempOpenNonblockFlag = 0
