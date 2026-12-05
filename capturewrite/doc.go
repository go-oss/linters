// Package capturewrite defines an Analyzer that detects direct writes from
// closures to local variables declared in enclosing functions.
//
// # Analyzer capturewrite
//
// capturewrite: report direct writes from closures to local variables declared in enclosing functions
//
// Assigning to a captured outer variable instead of declaring a closure-local
// variable with := can unintentionally mutate shared state or overwrite an
// outer err variable. capturewrite reports each identifier write targeting a
// variable declared in an enclosing function, along with its declaration site.
//
// Intentional writes can be suppressed by placing a line comment directly on
// the preceding line:
//
//	//capturewrite:ignore <reason>
package capturewrite
