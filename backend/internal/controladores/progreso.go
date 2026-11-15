// Archivo progreso.go
// Calcula el progreso de creditos CAE y publica las reglas de cada actividad.
package controladores

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"sistema-cae/internal/modelos"
	"sistema-cae/internal/servicios"
)

// listarReglasActividades publica las reglas oficiales de las ocho actividades reconocibles.
func (a *Aplicacion) listarReglasActividades(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.obtenerUsuarioAutenticado(w, r); !ok {
		return
	}
	escribirJSON(w, http.StatusOK, servicios.ReglasDeActividades())
}

// obtenerProgreso consulta el avance del estudiante autenticado o el de otro alumno a un revisor.
func (a *Aplicacion) obtenerProgreso(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	idUsuario := user.IDUsuario
	if esRevisor(user.RoleAcceso) && r.URL.Query().Get("id_usuario") != "" {
		id, err := strconv.Atoi(r.URL.Query().Get("id_usuario"))
		if err != nil || id <= 0 {
			escribirError(w, http.StatusBadRequest, "ID de estudiante inválido")
			return
		}
		var role string
		err = a.DB.QueryRowContext(r.Context(),
			"SELECT ROLE_ACCESO FROM USUARIOS WHERE ID_USUARIO = ? AND ACTIVO = 1", id,
		).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !esEstudiante(role)) {
			escribirError(w, http.StatusNotFound, "Estudiante no encontrado")
			return
		}
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudo validar el estudiante")
			return
		}
		idUsuario = id
	}

	progreso, err := a.calcularProgreso(r, idUsuario)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar el progreso")
		return
	}
	escribirJSON(w, http.StatusOK, progreso)
}

func (a *Aplicacion) calcularProgreso(r *http.Request, idUsuario int) (modelos.ProgresoCAE, error) {
	rows, err := a.DB.QueryContext(r.Context(), `
		SELECT s.ID_ACTIVIDAD, UPPER(TRIM(COALESCE(s.ESTADO_SOLICITUD, ''))),
		       d.CREDITOS_CALCULADOS, d.CREDITOS_RECONOCIDOS,
		       COALESCE(d.CARGA_HORARIA_EN_MINUTOS, 0), COALESCE(d.ORGANIZADOR, ''),
		       COALESCE(d.SEMANAS, 0), COALESCE(d.HORAS_SEMANALES, 0)
		FROM SOLICITUDES_CAES s
		LEFT JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE s.ID_USUARIO_SOLICITA = ?
	`, idUsuario)
	if err != nil {
		return modelos.ProgresoCAE{}, fmt.Errorf("consultar créditos por solicitud: %w", err)
	}
	filas := make([]servicios.FilaProgreso, 0)
	for rows.Next() {
		var fila servicios.FilaProgreso
		var calculados, reconocidos sql.NullFloat64
		if err := rows.Scan(
			&fila.IDActividad, &fila.Estado, &calculados, &reconocidos,
			&fila.CargaHorariaMinutos, &fila.Organizador, &fila.Semanas, &fila.HorasSemanales,
		); err != nil {
			_ = rows.Close()
			return modelos.ProgresoCAE{}, fmt.Errorf("leer crédito de solicitud: %w", err)
		}
		if calculados.Valid {
			fila.CreditosCalculados = &calculados.Float64
		}
		if reconocidos.Valid {
			fila.CreditosReconocidos = &reconocidos.Float64
		}
		filas = append(filas, fila)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return modelos.ProgresoCAE{}, fmt.Errorf("recorrer créditos por solicitud: %w", err)
	}
	if err := rows.Close(); err != nil {
		return modelos.ProgresoCAE{}, fmt.Errorf("cerrar consulta de créditos por solicitud: %w", err)
	}
	return servicios.CalcularProgreso(servicios.ReglasDeActividades(), filas)
}
