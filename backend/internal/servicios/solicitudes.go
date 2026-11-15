// Archivo solicitudes.go
// Asegura las tablas y columnas de solicitudes, documentos y historial.
package servicios

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// AsegurarEsquemaSolicitudes agrega columnas nuevas sin recrear tablas existentes.
func AsegurarEsquemaSolicitudes(ctx context.Context, db *sql.DB) error {
	if err := asegurarColumnas(ctx, db, "DETALLE_SOLICITUDES_CAES", []struct {
		nombre string
		tipo   string
	}{
		{"CREDITOS_CALCULADOS", "REAL"},
		{"ORGANIZADOR", "VARCHAR(16)"},
		{"MATERIA", "VARCHAR(120)"},
		{"SEMANAS", "INTEGER"},
		{"HORAS_SEMANALES", "REAL"},
		{"CARRERA", "VARCHAR(120)"},
		{"CREDITOS_RECONOCIDOS", "REAL"},
		{"JUSTIFICACION_AJUSTE", "VARCHAR(256)"},
	}); err != nil {
		return err
	}
	return asegurarColumnas(ctx, db, "SOLICITUDES_CAES", []struct {
		nombre string
		tipo   string
	}{
		{"ID_USUARIO_CARGA", "INTEGER"},
	})
}

// AsegurarEsquemaPanelAdministrativo migra créditos reconocidos e historial de estados.
func AsegurarEsquemaPanelAdministrativo(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciar migración del historial de solicitudes: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS HISTORIAL_SOLICITUDES_CAES (
			ID_HISTORIAL INTEGER PRIMARY KEY,
			ID_SOLICITUD_CAE INTEGER NOT NULL REFERENCES SOLICITUDES_CAES(ID_SOLICITUD_CAE),
			ESTADO_ANTERIOR VARCHAR(20),
			ESTADO_NUEVO VARCHAR(20) NOT NULL,
			ID_USUARIO INTEGER NOT NULL REFERENCES USUARIOS(ID_USUARIO),
			FECHA_HORA DATETIME NOT NULL,
			OBSERVACION VARCHAR(256)
		)
	`); err != nil {
		return fmt.Errorf("crear tabla de historial de solicitudes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS IDX_HISTORIAL_SOLICITUD_CAE
		ON HISTORIAL_SOLICITUDES_CAES (ID_SOLICITUD_CAE)
	`); err != nil {
		return fmt.Errorf("crear índice del historial de solicitudes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO HISTORIAL_SOLICITUDES_CAES
			(ID_SOLICITUD_CAE, ESTADO_ANTERIOR, ESTADO_NUEVO, ID_USUARIO, FECHA_HORA, OBSERVACION)
		SELECT s.ID_SOLICITUD_CAE, NULL, UPPER(TRIM(s.ESTADO_SOLICITUD)),
		       COALESCE(s.ID_USUARIO_CARGA, s.ID_USUARIO_SOLICITA),
		       COALESCE(s.FECHA_APROBACION_O_RECHAZO, s.FECHA_SOLICITUD) || ' ' ||
		           COALESCE(s.HORA_SOLICITUD, '00:00:00'),
		       NULLIF(TRIM(s.OBSERVACIONES), '')
		FROM SOLICITUDES_CAES s
		WHERE NOT EXISTS (
			SELECT 1 FROM HISTORIAL_SOLICITUDES_CAES h
			WHERE h.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		)
	`); err != nil {
		return fmt.Errorf("registrar solicitudes existentes en el historial: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmar migración del historial de solicitudes: %w", err)
	}
	return nil
}

// ConteoDatosBase guarda los conteos de las tablas principales que se informan al iniciar.
type ConteoDatosBase struct {
	Usuarios            int `json:"usuarios"`
	RegistrosPendientes int `json:"registros_pendientes"`
	Solicitudes         int `json:"solicitudes"`
	Detalles            int `json:"detalles"`
	Documentos          int `json:"documentos"`
	Historial           int `json:"historial"`
}

// ContarDatosBase cuenta las filas principales después de completar las migraciones.
func ContarDatosBase(ctx context.Context, db *sql.DB) (ConteoDatosBase, error) {
	var conteos ConteoDatosBase
	consultas := []struct {
		nombre  string
		destino *int
	}{
		{"USUARIOS", &conteos.Usuarios},
		{"USUARIOS_PENDIENTES", &conteos.RegistrosPendientes},
		{"SOLICITUDES_CAES", &conteos.Solicitudes},
		{"DETALLE_SOLICITUDES_CAES", &conteos.Detalles},
		{"DETALLE_DOCUMENT_SOLICITUD_CAES", &conteos.Documentos},
		{"HISTORIAL_SOLICITUDES_CAES", &conteos.Historial},
	}
	for _, consulta := range consultas {
		query := "SELECT COUNT(*) FROM " + consulta.nombre
		if err := db.QueryRowContext(ctx, query).Scan(consulta.destino); err != nil {
			return ConteoDatosBase{}, fmt.Errorf("contar filas de %s: %w", consulta.nombre, err)
		}
	}
	return conteos, nil
}

func asegurarColumnas(ctx context.Context, db *sql.DB, tabla string, nuevas []struct {
	nombre string
	tipo   string
}) error {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+tabla+")")
	if err != nil {
		return fmt.Errorf("consultar columnas de %s: %w", tabla, err)
	}
	columnas := make(map[string]bool)
	for rows.Next() {
		var id, notNull, primaryKey int
		var nombre, tipo string
		var valorPorDefecto sql.NullString
		if err := rows.Scan(&id, &nombre, &tipo, &notNull, &valorPorDefecto, &primaryKey); err != nil {
			_ = rows.Close()
			return fmt.Errorf("leer columnas de %s: %w", tabla, err)
		}
		columnas[strings.ToUpper(nombre)] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("recorrer columnas de %s: %w", tabla, err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("cerrar consulta de columnas de %s: %w", tabla, err)
	}

	for _, columna := range nuevas {
		if columnas[strings.ToUpper(columna.nombre)] {
			continue
		}
		statement := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tabla, columna.nombre, columna.tipo)
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("agregar columna %s a %s: %w", columna.nombre, tabla, err)
		}
	}
	return nil
}
