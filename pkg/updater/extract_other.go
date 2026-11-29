//go:build !darwin

package updater

// DefaultExtractor is the pure-Go zip reader everywhere but macOS.
func DefaultExtractor() Extractor { return ZipExtractor{} }
