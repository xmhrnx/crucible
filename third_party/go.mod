// Keeps vendored C/C++ sources out of the main module, so go test ./...
// and go vet ./... skip them.
module crucible/third_party

go 1.26.6
