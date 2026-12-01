package interpreter

import (
	"bytes"
	"testing"
)

func TestBinaryGetPutUsesOneBasedBytePositions(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["binary.dat"] = &memoryVBAStream{data: []byte{0x10, 0x20, 0x30, 0x40}}
	if err := ctx.OpenFileNumber(2, "binary.dat", VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
	position := int64(2)
	got, err := ctx.GetFileBytes(2, &position, 2)
	if err != nil || !bytes.Equal(got, []byte{0x20, 0x30}) { t.Fatalf("Get = %v, %v", got, err) }
	if err := ctx.PutFileBytes(2, &position, []byte{0xAA, 0xBB}); err != nil { t.Fatal(err) }
	if want := []byte{0x10, 0xAA, 0xBB, 0x40}; !bytes.Equal(fs.files["binary.dat"].data, want) { t.Fatalf("data = %v, want %v", fs.files["binary.dat"].data, want) }
	if _, err := ctx.GetFileBytes(2, nil, 8); err == nil { t.Fatal("expected short read at EOF") }
}

func TestRandomFileRecordsAreExplicitFixedLengthBytes(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["records.dat"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(3, "records.dat", VBAFileRandom, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(3, 4); err != nil { t.Fatal(err) }
	if err := ctx.PutFileRecord(3, 2, []byte{1, 2, 3, 4}); err != nil { t.Fatal(err) }
	if err := ctx.PutFileRecord(3, 1, []byte{5, 6, 7, 8}); err != nil { t.Fatal(err) }
	got, err := ctx.GetFileRecord(3, 2)
	if err != nil || !bytes.Equal(got, []byte{1, 2, 3, 4}) { t.Fatalf("record 2 = %v, %v", got, err) }
	if _, err := ctx.SeekFileRecord(3, 1); err != nil { t.Fatal(err) }
	if err := ctx.PutFileRecord(3, 1, []byte{1, 2}); err == nil { t.Fatal("expected record length validation") }
	if want := []byte{5, 6, 7, 8, 1, 2, 3, 4}; !bytes.Equal(fs.files["records.dat"].data, want) { t.Fatalf("records = %v, want %v", fs.files["records.dat"].data, want) }
}

func TestRandomRecordAPIRejectsBinaryMode(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(4, "bin", VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if err := ctx.SetRandomRecordLength(4, 8); err == nil { t.Fatal("expected mode validation") }
}
