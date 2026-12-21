//go:build js || wasip1

package govba

// The js/wasip1 syscall packages do not expose O_NONBLOCK. Keep the portable
// cleanup implementation buildable on these targets; native Unix targets
// retain the nonblocking flag used to avoid blocking on raced FIFO entries.
const recoveryTempOpenNonblockFlag = 0
