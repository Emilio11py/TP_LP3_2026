package services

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
