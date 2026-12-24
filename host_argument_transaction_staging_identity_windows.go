//go:build windows

package govba

import (
	"os"
	"reflect"
)

// Windows may recycle a directory file index immediately after its last
// pathname is renamed away. os.SameFile compares volume/file-index identity,
// which can therefore alias a newly-created directory generation. Include
// the NTFS creation timestamp so a recycled index is not mistaken for the
// directory whose lease is being cleaned up.
func sameHostArgumentTransactionStagingRootIdentity(a, b os.FileInfo) bool {
	if a == nil || b == nil || !os.SameFile(a, b) {
		return false
	}
	creationTime := func(info os.FileInfo) (reflect.Value, bool) {
		value := reflect.ValueOf(info.Sys())
		if !value.IsValid() || value.Kind() != reflect.Ptr || value.IsNil() {
			return reflect.Value{}, false
		}
		value = value.Elem()
		if value.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}
		field := value.FieldByName("CreationTime")
		if !field.IsValid() || !field.CanInterface() {
			return reflect.Value{}, false
		}
		return field, true
	}
	left, leftOK := creationTime(a)
	right, rightOK := creationTime(b)
	return leftOK && rightOK && reflect.DeepEqual(left.Interface(), right.Interface())
}
