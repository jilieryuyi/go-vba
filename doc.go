// Package govba provides the public embedding API for the GoVBA language
// runtime.
//
// A Session owns an isolated VBA evaluation context. Hosts can register VBA
// Class Module source, create class instances, and invoke public members through
// HostObject without importing internal interpreter, AST, or runtime packages.
// The Session and objects obtained from it must be serialized by the caller;
// concurrent use of one session is not supported.
package govba
