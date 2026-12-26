package cli

// These two tests need an extension SDK to stage: a Binary built with all four of the Go, Python, Rust and Lisp SDKs stripped has none, so no SDK is
// unstaged for diagnose to name and no staging fails for the startup to warn about. Any one of the four brings them back.
