//go:build !windows

package atomicfile

// busy : ailleurs que sous Windows, lire un fichier n'empêche pas de le
// remplacer.
func busy(error) bool { return false }
