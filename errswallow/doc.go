// Package errswallow defines an Analyzer that detects dead stores on captured
// error variables in closures and enclosing functions.
//
// # Analyzer errswallow
//
// errswallow: report assignments to captured error variables that are overwritten before being read
//
// When a captured error variable is assigned inside a closure (or in an
// enclosing function around an immediately-invoked closure) and then overwritten
// on all control-flow paths before being read, the earlier error is silently
// lost.
//
// Intentional overwrites can be suppressed by placing a line comment directly
// on the preceding line:
//
//	//errswallow:ignore <reason>
package errswallow
