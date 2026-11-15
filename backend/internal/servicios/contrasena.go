// Archivo contrasena.go
// Verifica credenciales y mantiene la compatibilidad con la base local.
package servicios

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strconv"
	"strings"
)

// VerificarContrasena compara la contraseña ingresada con el valor guardado.
func VerificarContrasena(password, stored string) bool {
	if !EsHashAnterior(stored) {
		// Los registros que aún no tienen el formato anterior se comparan directamente.
		return subtle.ConstantTimeCompare([]byte(password), []byte(stored)) == 1
	}
	// El formato anterior contiene algoritmo, iteraciones, sal y resultado codificados.
	parts := strings.Split(stored, "$")
	if len(parts) != 4 {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	// Se limita el rango para descartar hashes incorrectos o demasiado costosos de procesar.
	if err != nil || iterations < 100_000 || iterations > 2_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) < 16 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) != 32 {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false
	}
	// La comparación constante evita revelar coincidencias parciales por tiempo de respuesta.
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// EsHashAnterior identifica contraseñas guardadas con el formato anterior.
func EsHashAnterior(stored string) bool {
	return strings.HasPrefix(stored, "pbkdf2-sha256$")
}
