//go:build windows

package govba

import (
	"testing"
	"unsafe"
)

func TestWindowsTransactionStoreFileLinkInformationLayout(t *testing.T) {
	rootOffset, lengthOffset, nameOffset, minimumSize := windowsTransactionStoreFileLinkLayout()
	pointerSize := int(unsafe.Sizeof(uintptr(0)))
	wantRootOffset := pointerSize
	wantLengthOffset := wantRootOffset + pointerSize
	wantNameOffset := wantLengthOffset + 4
	wantMinimumSize := wantNameOffset + 2
	alignment := pointerSize
	wantMinimumSize = (wantMinimumSize + alignment - 1) &^ (alignment - 1)

	if rootOffset != wantRootOffset || lengthOffset != wantLengthOffset ||
		nameOffset != wantNameOffset || minimumSize != wantMinimumSize {
		t.Fatalf("FILE_LINK_INFORMATION layout = root:%d length:%d name:%d size:%d; want root:%d length:%d name:%d size:%d",
			rootOffset, lengthOffset, nameOffset, minimumSize,
			wantRootOffset, wantLengthOffset, wantNameOffset, wantMinimumSize)
	}
	if rootOffset%pointerSize != 0 || nameOffset%2 != 0 {
		t.Fatalf("FILE_LINK_INFORMATION fields are misaligned: root=%d name=%d", rootOffset, nameOffset)
	}
}
