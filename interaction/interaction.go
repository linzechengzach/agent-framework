// Package interaction defines a single-use request for human input.
package interaction

type Request struct{ ID, ApproverID, Question string }
