// Package procattr starts child processes without a console window on
// Windows: the app is a GUI program, and each console program it starts
// (the Python worker, uv) would otherwise open one.
package procattr
