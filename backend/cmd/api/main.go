package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tp-backend/internal/handlers"
	"tp-backend/internal/services"
)

// Prepara la base de datos y pone en marcha la API.
func main() {
	// La ruta y el puerto se pueden cambiar sin modificar el código.
	databasePath := obtenerValorDeEntornoOPredeterminado("DB_PATH", "data/sistema_cae.db")
	db, err := services.AbrirBaseDeDatos(context.Background(), databasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := services.ValidarEsquema(context.Background(), db); err != nil {
		log.Fatal(err)
	}
	// Prepara la estructura que utiliza el flujo de aprobación de nuevos usuarios.
	if err := services.AsegurarEsquemaGestionUsuarios(context.Background(), db); err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              ":" + strings.TrimPrefix(obtenerValorDeEntornoOPredeterminado("PORT", "8080"), ":"),
		Handler:           handlers.CrearEnrutador(db, obtenerValorDeEntornoOPredeterminado("FRONTEND_ORIGIN", "http://localhost:4200")),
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

// obtenerValorDeEntornoOPredeterminado devuelve una variable configurada o su valor por defecto.
func obtenerValorDeEntornoOPredeterminado(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
