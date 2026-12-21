//go:build linux
package govba

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Source: host_argument_transaction_mutation_batch_recovery_gate_open_linux_test.go

func TestRecoveryGateOpenRejectsSymlink(t *testing.T) {