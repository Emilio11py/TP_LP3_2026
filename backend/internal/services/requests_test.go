package services

import (
	"testing"
)

func TestAsegurarEsquemaSolicitudesEsAditivoEIdempotente(t *testing.T) {
	db, err := AbrirBaseDeDatos(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("cerrar base de datos de prueba: %v", err)
		}
	})
	if _, err := db.Exec(`
		CREATE TABLE SOLICITUDES_CAES (ID_SOLICITUD_CAE INTEGER PRIMARY KEY);
		CREATE TABLE DETALLE_SOLICITUDES_CAES (
			ID_DETALLE_SOLICITUD_CAE INTEGER PRIMARY KEY,
			ACTIVIDAD TEXT NOT NULL
		);
		INSERT INTO DETALLE_SOLICITUDES_CAES VALUES (1, 'Solicitud existente')
	`); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := AsegurarEsquemaSolicitudes(t.Context(), db); err != nil {
			t.Fatalf("migración de solicitudes: %v", err)
		}
	}

	columnas := make(map[string]bool)
	rows, err := db.Query("PRAGMA table_info(DETALLE_SOLICITUDES_CAES)")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, notNull, primaryKey int
		var nombre, tipo string
		var valorPorDefecto any
		if err := rows.Scan(&id, &nombre, &tipo, &notNull, &valorPorDefecto, &primaryKey); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		columnas[nombre] = true
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, nombre := range []string{
		"CREDITOS_CALCULADOS", "ORGANIZADOR", "MATERIA", "SEMANAS", "HORAS_SEMANALES",
	} {
		if !columnas[nombre] {
			t.Errorf("falta la columna %s", nombre)
		}
	}
	var actividad string
	if err := db.QueryRow("SELECT ACTIVIDAD FROM DETALLE_SOLICITUDES_CAES WHERE ID_DETALLE_SOLICITUD_CAE = 1").Scan(&actividad); err != nil {
		t.Fatal(err)
	}
	if actividad != "Solicitud existente" {
		t.Fatalf("la migración modificó una fila existente: %q", actividad)
	}
}
