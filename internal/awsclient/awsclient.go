// Package awsclient keeps the app small. A client of the AWS SDK has a method for
// everything its service can do, almost 900 for EC2. The linker leaves out what
// nobody uses, but not if the client gets into an interface, not even as a field
// of something else: Wails calls methods by name, so any of them may be needed.
//
// The types here have the methods the app uses, and only functions as fields,
// which hide the client. Without them, the app would be twice as large. To use
// another method, add it to the type of its service.
package awsclient

import "context"

// call is a method of a client.
type call[In, Out, Options any] func(context.Context, *In, ...func(*Options)) (*Out, error)
