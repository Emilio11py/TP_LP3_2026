// Archivo main.go
// Permite asignar un rol administrativo a una cuenta activa del sistema.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"sistema-cae/internal/servicios"
)

// Cambia el rol de un usuario activo desde la terminal.
func main() {
	document := flag.String("documento", "", "Número de documento del usuario")
	role := flag.String("rol", "", "Rol administrativo: dir_academica o dir_carrera")
	flag.Parse()

	normalizedRole := strings.ToLower(strings.TrimSpace(*role))
	// El comando solo permite asignar los dos roles administrativos conocidos.
	if flag.NArg() != 0 || strings.TrimSpace(*document) == "" ||
		(normalizedRole != "dir_academica" && normalizedRole != "dir_carrera") {
		log.Fatal("Uso: go run .\\cmd\\asignar-rol -documento NUMERO -rol dir_academica|dir_carrera")
	}

	db, err := servicios.AbrirBaseDeDatos(context.Background(), obtenerValorDeEntornoOPredeterminado("DB_PATH", "data/sistema_cae.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := servicios.ValidarEsquema(context.Background(), db); err != nil {
		log.Fatal(err)
	}

	var count int
	// Se exige una única cuenta activa para evitar modificar un usuario incorrecto.
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM USUARIOS WHERE CAST(NRO_CEDULA AS TEXT) = ? AND ACTIVO = 1",
		strings.TrimSpace(*document),
	).Scan(&count); err != nil {
		log.Fatal(err)
	}
	if count != 1 {
		log.Fatal("El documento no corresponde a un único usuario activo")
	}
	if _, err := db.Exec(
		"UPDATE USUARIOS SET ROLE_ACCESO = ? WHERE CAST(NRO_CEDULA AS TEXT) = ? AND ACTIVO = 1",
		normalizedRole, strings.TrimSpace(*document),
	); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Rol administrativo asignado al usuario seleccionado.")
}

// obtenerValorDeEntornoOPredeterminado devuelve una variable configurada o su valor por defecto.
func obtenerValorDeEntornoOPredeterminado(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
