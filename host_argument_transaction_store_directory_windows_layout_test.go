//go:build windows

package govba

import (
	"testing"
	"unsafe"
)

func TestWindowsTransactionStoreNativeStructureLayouts(t *testing.T) {
	pointerSize := int(unsafe.Sizeof(uintptr(0)))

	var unicodeString transactionStoreUnicodeString
	wantUnicodeBufferOffset := 4
	if pointerSize == 8 {
		wantUnicodeBufferOffset = 8
	}
	if got := int(unsafe.Offsetof(unicodeString.Buffer)); got != wantUnicodeBufferOffset {
		t.Fatalf("UNICODE_STRING.Buffer offset=%d, want %d", got, wantUnicodeBufferOffset)
	}
	if got, want := int(unsafe.Sizeof(unicodeString)), wantUnicodeBufferOffset+pointerSize; got != want {
		t.Fatalf("UNICODE_STRING size=%d, want %d", got, want)
	}

	var attributes transactionStoreObjectAttributes
	wantRootOffset := 4
	if pointerSize == 8 {
		wantRootOffset = 8
	}
	wantNameOffset := wantRootOffset + pointerSize
	wantAttributesOffset := wantNameOffset + pointerSize
	if got := int(unsafe.Offsetof(attributes.RootDirectory)); got != wantRootOffset {
		t.Fatalf("OBJECT_ATTRIBUTES.RootDirectory offset=%d, want %d", got, wantRootOffset)
	}
	if got := int(unsafe.Offsetof(attributes.ObjectName)); got != wantNameOffset {
		t.Fatalf("OBJECT_ATTRIBUTES.ObjectName offset=%d, want %d", got, wantNameOffset)
	}
	if got := int(unsafe.Offsetof(attributes.Attributes)); got != wantAttributesOffset {
		t.Fatalf("OBJECT_ATTRIBUTES.Attributes offset=%d, want %d", got, wantAttributesOffset)
	}
	wantAttributesSize := 24
	if pointerSize == 8 {
		wantAttributesSize = 48
	}
	if got := int(unsafe.Sizeof(attributes)); got != wantAttributesSize {
		t.Fatalf("OBJECT_ATTRIBUTES size=%d, want %d", got, wantAttributesSize)
	}

	var iosb transactionStoreIOStatusBlock
	if got, want := int(unsafe.Sizeof(iosb)), 2*pointerSize; got != want {
		t.Fatalf("IO_STATUS_BLOCK size=%d, want %d", got, want)
	}
}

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
