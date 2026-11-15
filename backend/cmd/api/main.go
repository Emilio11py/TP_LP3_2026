// Archivo main.go
// Arranca la base SQLite y levanta el servidor HTTP del Sistema CAE.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"sistema-cae/internal/controladores"
	"sistema-cae/internal/servicios"
)

// Prepara la base de datos y pone en marcha la API.
func main() {
	// La ruta y el puerto se pueden cambiar sin modificar el código.
	workingDirectory, err := os.Getwd()
	if err != nil {
		log.Fatalf("No se pudo determinar el directorio de trabajo: %v", err)
	}
	databasePath, err := resolverRutaBaseDatos(os.Getenv("DB_PATH"), workingDirectory)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Base de datos: %s", databasePath)
	db, err := servicios.AbrirBaseDeDatos(context.Background(), databasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := confirmarWALAntesDeCerrar(db); err != nil {
			log.Printf("No se pudo completar el checkpoint WAL: %v", err)
		}
		if err := db.Close(); err != nil {
			log.Printf("No se pudo cerrar la base de datos: %v", err)
		}
	}()
	if err := servicios.ValidarEsquema(context.Background(), db); err != nil {
		log.Fatal(err)
	}
	// Prepara la estructura que utiliza el flujo de aprobación de nuevos usuarios.
	if err := servicios.AsegurarEsquemaGestionUsuarios(context.Background(), db); err != nil {
		log.Fatal(err)
	}
	if err := servicios.AsegurarEsquemaSolicitudes(context.Background(), db); err != nil {
		log.Fatal(err)
	}
	if err := servicios.AsegurarEsquemaPanelAdministrativo(context.Background(), db); err != nil {
		log.Fatal(err)
	}
	conteos, err := servicios.ContarDatosBase(context.Background(), db)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf(
		"Datos: usuarios=%d, registros_pendientes=%d, solicitudes=%d, detalles=%d, documentos=%d, historial=%d",
		conteos.Usuarios, conteos.RegistrosPendientes, conteos.Solicitudes,
		conteos.Detalles, conteos.Documentos, conteos.Historial,
	)

	server := &http.Server{
		Addr:              ":" + strings.TrimPrefix(obtenerValorDeEntornoOPredeterminado("PORT", "8080"), ":"),
		Handler:           controladores.CrearEnrutador(db, obtenerValorDeEntornoOPredeterminado("FRONTEND_ORIGIN", "http://localhost:4200")),
		ReadHeaderTimeout: 5 * time.Second,
	}
	// Detecta Ctrl+C o la señal de cierre para terminar sin interrumpir peticiones activas.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErrors := make(chan error, 1)
	go func() {
		// El servidor escucha en paralelo mientras main espera una señal de cierre o un error.
		log.Printf("API disponible en http://localhost%s", server.Addr)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("Error del servidor: %v", err)
		}
	case <-ctx.Done():
		// Se da un margen corto para cerrar conexiones y terminar las peticiones en curso.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Error al cerrar el servidor: %v", err)
		}
	}
}

func resolverRutaBaseDatos(configurada, directorioTrabajo string) (string, error) {
	configurada = strings.TrimSpace(configurada)
	if configurada != "" {
		candidata := configurada
		if !filepath.IsAbs(candidata) {
			candidata = filepath.Join(directorioTrabajo, candidata)
		}
		ruta, err := filepath.Abs(candidata)
		if err != nil {
			return "", fmt.Errorf("resolver DB_PATH: %w", err)
		}
		if err := validarArchivoBase(ruta); err != nil {
			return "", fmt.Errorf("DB_PATH no apunta a una base existente: %w", err)
		}
		return ruta, nil
	}

	directorios := []string{directorioTrabajo}
	for actual := directorioTrabajo; ; {
		padre := filepath.Dir(actual)
		if padre == actual {
			break
		}
		directorios = append(directorios, padre)
		actual = padre
	}
	for _, directorio := range directorios {
		candidatos := []string{
			filepath.Join(directorio, "backend", "data", "sistema_cae.db"),
			filepath.Join(directorio, "data", "sistema_cae.db"),
		}
		if filepath.Base(directorio) == "backend" {
			candidatos[0], candidatos[1] = candidatos[1], candidatos[0]
		}
		for _, candidato := range candidatos {
			ruta, err := filepath.Abs(candidato)
			if err != nil {
				return "", fmt.Errorf("resolver ruta de base de datos: %w", err)
			}
			if err := validarArchivoBase(ruta); err == nil {
				return ruta, nil
			}
		}
	}
	return "", fmt.Errorf("no se encontró una base SQLite existente; configure DB_PATH o cree backend\\data\\sistema_cae.db")
}

func validarArchivoBase(ruta string) error {
	informacion, err := os.Stat(ruta)
	if err != nil {
		return fmt.Errorf("%s: %w", ruta, err)
	}
	if !informacion.Mode().IsRegular() {
		return fmt.Errorf("%s no es un archivo regular", ruta)
	}
	return nil
}

func confirmarWALAntesDeCerrar(db *sql.DB) error {
	var modo string
	if err := db.QueryRowContext(context.Background(), "PRAGMA journal_mode").Scan(&modo); err != nil {
		return fmt.Errorf("consultar modo de journal SQLite: %w", err)
	}
	if !strings.EqualFold(modo, "wal") {
		return nil
	}
	var ocupada, paginasWAL, paginasCheckpoint int
	if err := db.QueryRowContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)").Scan(
		&ocupada, &paginasWAL, &paginasCheckpoint,
	); err != nil {
		return fmt.Errorf("ejecutar checkpoint WAL: %w", err)
	}
	if ocupada != 0 {
		return fmt.Errorf("checkpoint WAL ocupado (%d páginas pendientes, %d copiadas)", paginasWAL, paginasCheckpoint)
	}
	return nil
}

// obtenerValorDeEntornoOPredeterminado devuelve una variable configurada o su valor por defecto.
func obtenerValorDeEntornoOPredeterminado(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
