// Archivo solicitudes_test.go
// Archivo del Sistema CAE.
package servicios

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAsegurarEsquemaSolicitudesEsAditivoEIdempotente(t *testing.T) {
	db, err := AbrirBaseDeDatos(t.Context(), filepath.Join(t.TempDir(), "test.db"))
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
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatalf("iterar columnas de DETALLE_SOLICITUDES_CAES: %v", err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, nombre := range []string{
		"CREDITOS_CALCULADOS", "ORGANIZADOR", "MATERIA", "SEMANAS",
		"HORAS_SEMANALES", "CREDITOS_RECONOCIDOS", "JUSTIFICACION_AJUSTE",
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

func TestMigracionHistorialEsIdempotenteYCompletaSolicitudesExistentes(t *testing.T) {
	db, err := AbrirBaseDeDatos(t.Context(), filepath.Join(t.TempDir(), "historial.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("cerrar base temporal: %v", err)
		}
	})
	for _, esquema := range []string{
		`CREATE TABLE USUARIOS (ID_USUARIO INTEGER PRIMARY KEY)`,
		`CREATE TABLE SOLICITUDES_CAES (
			ID_SOLICITUD_CAE INTEGER PRIMARY KEY, FECHA_SOLICITUD DATE NOT NULL,
			HORA_SOLICITUD TIME NOT NULL, ID_ACTIVIDAD INTEGER NOT NULL,
			ID_USUARIO_SOLICITA INTEGER NOT NULL, ESTADO_SOLICITUD VARCHAR(20) NOT NULL,
			OBSERVACIONES VARCHAR(256),
			FECHA_APROBACION_O_RECHAZO DATE, ID_USUARIO_APRUEBA_O_RECHAZA INTEGER,
			ID_USUARIO_CARGA INTEGER
		)`,
		`CREATE TABLE DETALLE_SOLICITUDES_CAES (
			ID_DETALLE_SOLICITUD_CAE INTEGER PRIMARY KEY,
			ID_SOLICITUD_CAE INTEGER NOT NULL, FECHA_ACTIVIDAD DATE NOT NULL,
			ACTIVIDAD TEXT NOT NULL, CARGA_HORARIA_EN_MINUTOS INTEGER NOT NULL
		)`,
		`INSERT INTO USUARIOS VALUES (1), (2)`,
		`INSERT INTO SOLICITUDES_CAES
			VALUES (10, '2026-11-14', '18:04:00', 2, 1, 'APROBADO', NULL, '2026-11-15', 2, 2),
			       (11, '2026-11-14', '18:05:00', 2, 1, 'PENDIENTE', NULL, NULL, NULL, NULL)`,
	} {
		if _, err := db.Exec(esquema); err != nil {
			t.Fatal(err)
		}
	}
	if err := AsegurarEsquemaSolicitudes(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := AsegurarEsquemaPanelAdministrativo(t.Context(), db); err != nil {
			t.Fatal(err)
		}
	}
	var cantidad int
	if err := db.QueryRow("SELECT COUNT(*) FROM HISTORIAL_SOLICITUDES_CAES").Scan(&cantidad); err != nil {
		t.Fatal(err)
	}
	if cantidad != 2 {
		t.Fatalf("filas históricas migradas = %d, se esperaban 2", cantidad)
	}
	var actor int
	var fecha, estado string
	if err := db.QueryRow(`
		SELECT ID_USUARIO, FECHA_HORA, ESTADO_NUEVO
		FROM HISTORIAL_SOLICITUDES_CAES WHERE ID_SOLICITUD_CAE = 10
	`).Scan(&actor, &fecha, &estado); err != nil {
		t.Fatal(err)
	}
	if actor != 2 || !strings.HasPrefix(fecha, "2026-11-15") || estado != "APROBADO" {
		t.Fatalf("registro legado = actor %d, fecha %q, estado %q", actor, fecha, estado)
	}
	if err := db.QueryRow(`
		SELECT ID_USUARIO FROM HISTORIAL_SOLICITUDES_CAES WHERE ID_SOLICITUD_CAE = 11
	`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	if actor != 1 {
		t.Fatalf("actor de solicitud sin cargador = %d, se esperaba al solicitante 1", actor)
	}
}
