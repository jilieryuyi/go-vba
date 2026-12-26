package interpreter

import (
	"errors"
	"fmt"
	"io"
	"math"
)

var errInvalidVBAStreamPosition = errors.New("invalid current seek position")

// SetRandomRecordLength configures the fixed record size for a file opened in
// Random mode. VBA's Open ... Len clause will be wired to this primitive by
// the statement executor; keeping the layout explicit avoids Go struct ABI
// assumptions.
func (c *EvaluationContext) SetRandomRecordLength(number int, length int) error {
	file := c.openFile(number, "Open Len")
	if file == nil {
		return fmt.Errorf("%w: Open Len file number %d is not open", ErrBadFileNumber, number)
	}
	if file.mode != VBAFileRandom {
		return fmt.Errorf("%w: Open Len file number %d is not open in Random mode", ErrBadFileMode, number)
	}
	if length < 1 || length > math.MaxInt16 {
		return fmt.Errorf("Open Len: Random record length must be in the range 1 to %d", math.MaxInt16)
	}
	file.recordLen = int64(length)
	return nil
}

// seekVBAStreamStart verifies that a provider honored an absolute seek.
// io.Seeker requires the returned position to be the new offset; accepting a
// mismatched value would make subsequent VBA Get/Put operations address the
// wrong bytes even though the provider reported success.
func seekVBAStreamStart(stream VBAFileStream, offset int64) error {
	original, err := seekVBAStreamCurrent(stream)
	if err != nil {
		return fmt.Errorf("read original stream position: %w", err)
	}
	position, seekErr := stream.Seek(offset, io.SeekStart)
	if seekErr == nil && position == offset {
		return nil
	}
	if seekErr == nil {
		seekErr = fmt.Errorf("invalid seek position %d; requested %d", position, offset)
	}

	// A provider may move the cursor before returning an error or an
	// inconsistent position. Restore and verify the original cursor so a
	// failed positioning operation cannot corrupt subsequent implicit I/O.
	_, restoreErr := stream.Seek(original, io.SeekStart)
	if restoreErr == nil {
		var restored int64
		restored, restoreErr = seekVBAStreamCurrent(stream)
		if restoreErr == nil && restored != original {
			restoreErr = fmt.Errorf("restored position is %d; want %d", restored, original)
		}
	}
	if restoreErr != nil {
		return fmt.Errorf("%w (also failed to restore stream position %d: %w)", seekErr, original, restoreErr)
	}
	return seekErr
}

// seekVBAStreamCurrent returns the provider's current absolute position
// and rejects negative offsets, which cannot represent a valid file position.
func seekVBAStreamCurrent(stream VBAFileStream) (int64, error) {
	position, err := stream.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	if position < 0 {
		return 0, fmt.Errorf("%w %d", errInvalidVBAStreamPosition, position)
	}
	return position, nil
}

// readFullVBAStream mirrors io.ReadFull while rejecting malformed provider
// counts before they can be mistaken for a complete read.
func readFullVBAStream(stream VBAFileStream, data []byte) (int, error) {
	total := 0
	emptyReads := 0
	scratch := make([]byte, len(data))
	for total < len(data) {
		// Isolate provider writes until its byte count has been validated.
		// A broken Read implementation may modify its argument even when it
		// returns an impossible count; never let that corrupt caller storage.
		chunk := scratch[:len(data)-total]
		n, err := stream.Read(chunk)
		if n < 0 || n > len(chunk) {
			return total, fmt.Errorf("invalid byte count %d for %d-byte buffer", n, len(chunk))
		}
		copy(data[total:total+n], chunk[:n])
		total += n
		if total == len(data) {
			return total, nil
		}
		if err != nil {
			if err == io.EOF && total > 0 {
				return total, io.ErrUnexpectedEOF
			}
			return total, err
		}
		if n == 0 {
			emptyReads++
			if emptyReads >= 100 {
				return total, io.ErrNoProgress
			}
		} else {
			emptyReads = 0
		}
	}
	return total, nil
}

// GetFileBytes reads count raw bytes. position, when supplied, is a 1-based
// byte offset as used by Binary-mode Get; nil reads from the current position.
// PeekFileBytes snapshots the remaining Binary stream bytes without changing
// the caller-visible cursor or last-Get state. The returned offset is zero-based.
func (c *EvaluationContext) PeekFileBytes(number int, position *int64) ([]byte, int64, error) {
	file := c.openFile(number, "Get")
	if file == nil { return nil, 0, fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number) }
	if file.mode != VBAFileBinary { return nil, 0, fmt.Errorf("%w: Peek requires Binary mode", ErrBadFileMode) }
	if file.access == VBAFileWrite { return nil, 0, fmt.Errorf("%w: Get file number %d is not readable", ErrBadFileMode, number) }
	start, err := seekVBAStreamCurrent(file.stream)
	if err != nil { return nil, 0, fmt.Errorf("Get: get position: %w", err) }
	if position != nil {
		if *position < 1 { return nil, 0, fmt.Errorf("Get: position must be greater than zero") }
		start = *position - 1
	}
	size, err := vbaStreamSize(file.stream)
	if err != nil { return nil, 0, fmt.Errorf("Get: get stream size: %w", err) }
	if start > size { return nil, 0, fmt.Errorf("Get: position %d exceeds stream size %d", start+1, size) }
	if size-start > int64(int(^uint(0)>>1)) { return nil, 0, fmt.Errorf("Get: remaining stream is too large to decode") }
	original, err := seekVBAStreamCurrent(file.stream)
	if err != nil { return nil, 0, fmt.Errorf("Get: save stream position: %w", err) }
	restore := func() error {
		if restoreErr := seekVBAStreamStart(file.stream, original); restoreErr != nil { return fmt.Errorf("restore stream position: %w", restoreErr) }
		return nil
	}
	if err := seekVBAStreamStart(file.stream, start); err != nil { return nil, 0, fmt.Errorf("Get: seek: %w", err) }
	data := make([]byte, int(size-start))
	_, readErr := readFullVBAStream(file.stream, data)
	restoreErr := restore()
	if readErr != nil { return nil, 0, fmt.Errorf("Get: stage remaining Binary bytes: %w", readErr) }
	if restoreErr != nil { return nil, 0, restoreErr }
	return data, start, nil
}

// CommitPeekedFileBytes advances the Binary cursor only after a staged value
// has decoded successfully. start is zero-based and count is the consumed width.
func (c *EvaluationContext) CommitPeekedFileBytes(number int, start int64, count int) error {
	file := c.openFile(number, "Get")
	if file == nil { return fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number) }
	if file.mode != VBAFileBinary || start < 0 || count < 0 || int64(count) > math.MaxInt64-start {
		return fmt.Errorf("Get: invalid staged Binary read commit")
	}
	end := start + int64(count)
	if err := seekVBAStreamStart(file.stream, end); err != nil { return fmt.Errorf("Get: commit Binary cursor: %w", err) }
	file.lastLoc = end
	file.binaryLocPreserved = false
	file.lastGetIncomplete = false
	return nil
}

// CommitIncompletePeekedFileBytes records a staged Binary UDT read that reached
// the physical end of the stream before the value could be decoded. The
// destination remains untouched; the cursor and EOF state reflect the
// incomplete Get, just as they do for a short raw GetFileBytes read.
func (c *EvaluationContext) CommitIncompletePeekedFileBytes(number int, start int64, available int) error {
	file := c.openFile(number, "Get")
	if file == nil { return fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number) }
	if file.mode != VBAFileBinary || start < 0 || available < 0 || int64(available) > math.MaxInt64-start {
		return fmt.Errorf("Get: invalid incomplete staged Binary read")
	}
	end := start + int64(available)
	size, err := vbaStreamSize(file.stream)
	if err != nil { return fmt.Errorf("Get: get stream size: %w", err) }
	if end != size { return fmt.Errorf("Get: incomplete staged Binary read ends at %d, physical EOF is %d", end, size) }
	if err := seekVBAStreamStart(file.stream, end); err != nil { return fmt.Errorf("Get: commit incomplete Binary cursor: %w", err) }
	file.lastLoc = end
	file.binaryLocPreserved = false
	file.lastGetIncomplete = true
	return nil
}

func (c *EvaluationContext) GetFileBytes(number int, position *int64, count int) ([]byte, error) {
	file := c.openFile(number, "Get")
	if file == nil {
		return nil, fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Get"); err != nil {
		return nil, fmt.Errorf("Get file number %d: %w", number, err)
	}
	if file.mode != VBAFileBinary {
		return nil, fmt.Errorf("%w: Get requires Binary mode", ErrBadFileMode)
	}
	if count < 0 {
		return nil, fmt.Errorf("Get: byte count cannot be negative")
	}
	if position != nil {
		if *position < 1 {
			return nil, fmt.Errorf("Get: position must be greater than zero")
		}
		if err := seekVBAStreamStart(file.stream, *position-1); err != nil {
			file.binaryLocPreserved = true
			return nil, fmt.Errorf("Get: seek: %w", err)
		}
	}
	start, err := seekVBAStreamCurrent(file.stream)
	if err != nil {
		if position != nil {
			file.binaryLocPreserved = true
		}
		return nil, fmt.Errorf("Get: get position: %w", err)
	}
	if position != nil {
		start = *position - 1
	}
	data := make([]byte, count)
	if count == 0 {
		// A zero-byte Get completes without attempting a read; it supersedes
		// any prior incomplete Get for EOF's "last executed Get" semantics.
		// It consumes no bytes, so do not let an explicit or stale provider
		// cursor replace the last confirmed Binary Loc.
		file.lastGetIncomplete = false
		file.binaryLocPreserved = true
		return data, nil
	}
	if n, err := readFullVBAStream(file.stream, data); err != nil {
		// EOF describes the most recent Get attempt. A non-EOF provider
		// failure must not leave a stale incomplete-read result from an
		// earlier operation.
		physicalEOF := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		file.lastGetIncomplete = physicalEOF
		// Retain the last consumed byte boundary for provider-error
		// fallback and diagnostics. The public Binary Loc query uses the
		// current stream cursor, including explicit Seek repositioning.
		// A bounded no-progress failure still follows bytes the provider
		// already accepted. Publish that consumed Binary boundary just as
		// for a physical short read, while keeping EOF false. Other provider
		// failures retain the prior completed Loc for compatibility.
		if (physicalEOF || errors.Is(err, io.ErrNoProgress)) && n > 0 {
			file.lastLoc = start + int64(n)
			file.binaryLocPreserved = false
		} else {
			// The attempted read did not publish a new logical byte
			// boundary. An explicit position may have moved the provider
			// cursor even though no bytes were consumed (for example, an
			// exact-EOF or beyond-EOF Get); keep Loc at the last confirmed
			// position until a later successful/partial Get or Put.
			file.binaryLocPreserved = true
		}
		// Preserve bytes actually consumed. The caller must still treat the
		// error as authoritative and must not commit a partial VBA value.
		return data[:n], fmt.Errorf("Get: read %d of %d bytes: %w", n, count, err)
	}
	file.lastGetIncomplete = false
	file.lastLoc = start + int64(len(data))
	file.binaryLocPreserved = false
	return data, nil
}

// PutFileBytes writes raw bytes. position is an optional 1-based byte offset.
// It intentionally accepts bytes rather than Go values: VBA type serialization
// must be defined by a separate, explicit layout layer.
func (c *EvaluationContext) PutFileBytes(number int, position *int64, data []byte) error {
	file := c.openFile(number, "Put")
	if file == nil {
		return fmt.Errorf("%w: Put file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Put"); err != nil {
		return fmt.Errorf("Put file number %d: %w", number, err)
	}
	if file.mode != VBAFileBinary {
		return fmt.Errorf("%w: Put requires Binary mode", ErrBadFileMode)
	}
	start, err := seekVBAStreamCurrent(file.stream)
	if err != nil {
		return fmt.Errorf("Put: get position: %w", err)
	}
	if position != nil {
		if *position < 1 {
			return fmt.Errorf("Put: position must be greater than zero")
		}
		start = *position - 1
		if err := seekVBAStreamStart(file.stream, start); err != nil {
			file.binaryLocPreserved = true
			return fmt.Errorf("Put: seek: %w", err)
		}
	}
	if len(data) == 0 {
		return nil
	}
	n, err := file.stream.Write(data)
	if n > 0 && n <= len(data) {
		file.lastLoc = start + int64(n)
		file.binaryLocPreserved = false
	}
	if n < 0 || n > len(data) {
		file.binaryLocPreserved = true
		return fmt.Errorf("Put: invalid byte count %d for %d-byte buffer", n, len(data))
	}
	if n == 0 && (err != nil || len(data) > 0) {
		// Explicit positioning can move the provider cursor even when the
		// write makes no progress. Keep Loc at the last confirmed byte
		// boundary until a later write publishes actual progress.
		file.binaryLocPreserved = true
	}
	if err != nil {
		if n > 0 && n < len(data) {
			return fmt.Errorf("Put: write %d of %d bytes: %w", n, len(data), errors.Join(ErrDiskFull, err))
		}
		return fmt.Errorf("Put: write %d of %d bytes: %w", n, len(data), err)
	}
	if n != len(data) {
		return fmt.Errorf("Put: write %d of %d bytes: %w", n, len(data), io.ErrShortWrite)
	}
	return nil
}

// GetFileRecord reads one fixed-length Random-mode record. record is 1-based;
// recordLength is configured through SetRandomRecordLength.
func randomRecordOffset(record, recordLength int64) (int64, error) {
	if record < 1 {
		return 0, fmt.Errorf("record number must be greater than zero")
	}
	// Get, Put, and Seek take a Variant (Long) record number. The public
	// file-pointer position is therefore limited to the positive VBA Long
	// range even though the backing Go stream uses int64 byte offsets.
	if record > math.MaxInt32 {
		return 0, fmt.Errorf("record number %d exceeds the VBA Long maximum %d", record, int64(math.MaxInt32))
	}
	if recordLength < 1 {
		return 0, fmt.Errorf("record length must be positive")
	}
	index := record - 1
	// A valid record must fit in the signed file-position range, not merely
	// have a representable starting offset.
	if index > (math.MaxInt64-recordLength)/recordLength {
		return 0, fmt.Errorf("record %d range overflows int64", record)
	}
	return index * recordLength, nil
}

func (c *EvaluationContext) GetFileRecord(number int, record int64) ([]byte, error) {
	file := c.openFile(number, "Get")
	if file == nil {
		return nil, fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Get"); err != nil {
		return nil, fmt.Errorf("Get file number %d: %w", number, err)
	}
	if file.mode != VBAFileRandom || file.recordLen < 1 {
		return nil, fmt.Errorf("%w: Get requires Random mode and a record length", ErrBadFileMode)
	}
	offset, err := randomRecordOffset(record, file.recordLen)
	if err != nil {
		return nil, fmt.Errorf("Get: %w", err)
	}
	// A record whose start is beyond EOF does not move the stream cursor.
	// A record beginning exactly at EOF is still positioned at that boundary,
	// allowing the subsequent read to distinguish EOF from a truncated record.
	size, err := vbaStreamSize(file.stream)
	if err != nil {
		return nil, fmt.Errorf("Get: get stream size: %w", err)
	}
	if offset > size {
		file.lastGetIncomplete = true
		return nil, fmt.Errorf("Get: read record %d: read 0 of %d bytes: %w", record, file.recordLen, io.EOF)
	}
	if err := seekVBAStreamStart(file.stream, offset); err != nil {
		return nil, fmt.Errorf("Get: seek record %d: %w", record, err)
	}
	data := make([]byte, int(file.recordLen))
	if n, err := readFullVBAStream(file.stream, data); err != nil {
		// EOF describes the most recent Get attempt. A non-EOF provider
		// failure clears stale incomplete-read state rather than carrying an
		// earlier EOF result forward.
		file.lastGetIncomplete = errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		// An incomplete Get does not complete a record operation. Preserve
		// the last completed Random record (or the initial Loc value) just as
		// failed Get operations preserve destination state.
		// Match Binary Get's partial-read contract while retaining the
		// record-specific error context. No complete record is returned.
		return data[:n], fmt.Errorf("Get: read record %d: read %d of %d bytes: %w", record, n, len(data), err)
	}
	file.lastGetIncomplete = false
	file.lastLoc = record
	file.binaryLocPreserved = false
	return data, nil
}

// PutFileRecord writes the serialized data for one Random-mode record. Short
// payloads leave any pre-existing remainder untouched; bytes created when the
// record extends beyond EOF are provider-defined. MS-VBAL leaves the remainder
// undefined, so preserving existing bytes is an implementation choice rather
// than a protocol guarantee. Successful writes leave the stream at the next
// record boundary.
func (c *EvaluationContext) PutFileRecord(number int, record int64, data []byte) error {
	file := c.openFile(number, "Put")
	if file == nil {
		return fmt.Errorf("%w: Put file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Put"); err != nil {
		return fmt.Errorf("Put file number %d: %w", number, err)
	}
	if file.mode != VBAFileRandom || file.recordLen < 1 {
		return fmt.Errorf("%w: Put requires Random mode and a record length", ErrBadFileMode)
	}
	offset, err := randomRecordOffset(record, file.recordLen)
	if err != nil {
		return fmt.Errorf("Put: %w", err)
	}
	if int64(len(data)) > file.recordLen {
		return fmt.Errorf("Put: %w: record has %d bytes; configured length is %d", ErrBadRecordLength, len(data), file.recordLen)
	}
	if err := seekVBAStreamStart(file.stream, offset); err != nil {
		return fmt.Errorf("Put: seek record %d: %w", record, err)
	}
	n, err := file.stream.Write(data)
	if n < 0 || n > len(data) {
		return fmt.Errorf("Put: write record %d: invalid byte count %d for %d-byte buffer", record, n, len(data))
	}
	// Publish the record position as soon as the complete payload has been
	// accepted. A provider may report an ancillary error together with a full
	// byte count; the caller still receives that error, but the write happened.
	if n == len(data) {
		file.lastLoc = record
		file.binaryLocPreserved = false
	}
	if err != nil {
		if n > 0 && n < len(data) {
			return fmt.Errorf("Put: write record %d: wrote %d of %d bytes: %w", record, n, len(data), errors.Join(ErrDiskFull, err))
		}
		return fmt.Errorf("Put: write record %d: wrote %d of %d bytes: %w", record, n, len(data), err)
	}
	if n != len(data) {
		return fmt.Errorf("Put: write record %d: wrote %d of %d bytes: %w", record, n, len(data), io.ErrShortWrite)
	}
	// Random Put consumes the complete configured record extent even when
	// the serialized payload is shorter. Existing bytes in the remainder are
	// preserved; newly allocated bytes are supplied by the stream provider.
	// Publish the payload before extending so a failed resize retains the
	// accepted prefix and can be retried without losing the write.
	if int64(n) < file.recordLen {
		if err := extendVBAFileForSeek(file, offset+file.recordLen); err != nil {
			return fmt.Errorf("Put: complete record %d extent: %w", record, err)
		}
	}
	// The record has been written even if repositioning to the next
	// implicit record subsequently fails.
	if err := seekVBAStreamStart(file.stream, offset+file.recordLen); err != nil {
		return fmt.Errorf("Put: advance past record %d: %w", record, err)
	}
	return nil
}

// SeekFileRecord positions a Random-mode stream at the start of a 1-based
// record. The return value is the 1-based record number.
func (c *EvaluationContext) SeekFileRecord(number int, record int64) (int64, error) {
	file := c.openFile(number, "Seek")
	if file == nil {
		return 0, fmt.Errorf("%w: Seek file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Seek"); err != nil {
		return 0, fmt.Errorf("Seek file number %d: %w", number, err)
	}
	if file.mode != VBAFileRandom || file.recordLen < 1 {
		return 0, fmt.Errorf("%w: Seek requires Random mode and a record length", ErrBadFileMode)
	}
	offset, err := randomRecordOffset(record, file.recordLen)
	if err != nil {
		return 0, fmt.Errorf("Seek: %w", err)
	}
	// Random positions are record numbers; convert the target record to
	// its byte extent before applying the shared §5.4.5.3 extension rule.
	if err := extendVBAFileForSeek(file, offset+file.recordLen); err != nil {
		return 0, fmt.Errorf("Seek: %w", err)
	}
	if err := seekVBAStreamStart(file.stream, offset); err != nil {
		return 0, fmt.Errorf("Seek: %w", err)
	}
	// Seek changes only the stream cursor. Random Loc remains the last
	// successfully completed Get/Put record (or zero before either operation).
	// In particular, a successful Seek must not publish a record as completed.
	return record, nil
}
