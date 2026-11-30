//go:build !darwin

package biometria

// Disponivel: fora do macOS não há Touch ID.
func Disponivel() bool { return false }

// Autenticar: fora do macOS não há Touch ID.
func Autenticar(string) error { return ErrIndisponivel }
