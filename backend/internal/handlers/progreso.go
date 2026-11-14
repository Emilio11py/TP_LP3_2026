package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"tp-backend/internal/models"
	"tp-backend/internal/services"
)

const metaCAE = 20

// listarReglasActividades publica las reglas oficiales de las ocho actividades reconocibles.
func (a *App) listarReglasActividades(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.obtenerUsuarioAutenticado(w, r); !ok {
		return
	}
	escribirJSON(w, http.StatusOK, services.ReglasDeActividades())
}

// obtenerProgreso consulta el avance del estudiante autenticado o el de otro alumno a un revisor.
func (a *App) obtenerProgreso(w http.ResponseWriter, r *http.Request) {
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

func (a *App) calcularProgreso(r *http.Request, idUsuario int) (models.ProgresoCAE, error) {
	reglas := services.ReglasDeActividades()
	progreso := models.ProgresoCAE{
		Meta:         metaCAE,
		PorActividad: make([]models.ProgresoActividad, len(reglas)),
	}
	indices := make(map[int]int, len(reglas))
	for i, regla := range reglas {
		progreso.PorActividad[i] = models.ProgresoActividad{
			IDActividad: regla.IDActividad,
			Nombre:      regla.Nombre,
			Tope:        regla.TopeAcumulado,
		}
		indices[regla.IDActividad] = i
	}

	rows, err := a.DB.QueryContext(r.Context(), `
		SELECT s.ID_ACTIVIDAD, UPPER(TRIM(COALESCE(s.ESTADO_SOLICITUD, ''))),
		       d.CREDITOS_CALCULADOS, COALESCE(d.CARGA_HORARIA_EN_MINUTOS, 0),
		       COALESCE(d.ORGANIZADOR, ''), COALESCE(d.SEMANAS, 0),
		       COALESCE(d.HORAS_SEMANALES, 0)
		FROM SOLICITUDES_CAES s
		LEFT JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE s.ID_USUARIO_SOLICITA = ?
	`, idUsuario)
	if err != nil {
		return models.ProgresoCAE{}, fmt.Errorf("consultar créditos por solicitud: %w", err)
	}
	for rows.Next() {
		var idActividad int
		var estado string
		var creditos sql.NullFloat64
		var cargaMinutos, semanas int
		var organizador string
		var horasSemanales float64
		if err := rows.Scan(
			&idActividad, &estado, &creditos, &cargaMinutos, &organizador, &semanas, &horasSemanales,
		); err != nil {
			_ = rows.Close()
			return models.ProgresoCAE{}, fmt.Errorf("leer crédito de solicitud: %w", err)
		}
		indice, existe := indices[idActividad]
		if !existe {
			continue
		}
		valorCreditos := creditos.Float64
		if !creditos.Valid {
			horas := float64(cargaMinutos) / 60
			datos := services.DatosCalculo{Horas: horas, Organizador: organizador}
			if idActividad == 1 || idActividad == 4 {
				datos.Semanas = semanas
				datos.HorasSemanales = horasSemanales
				if datos.Semanas <= 0 {
					datos.Semanas = 1
				}
				if datos.HorasSemanales <= 0 {
					datos.HorasSemanales = horas
				}
			}
			valorCreditos, err = services.CalcularCreditos(idActividad, datos)
			if err != nil {
				_ = rows.Close()
				return models.ProgresoCAE{}, fmt.Errorf("calcular créditos de solicitud %d: %w", idActividad, err)
			}
		}
		actividad := &progreso.PorActividad[indice]
		actividad.CantidadSolicitudes++
		switch estado {
		case "APROBADO":
			actividad.Aprobado += valorCreditos
		case "PENDIENTE", "EN_REVISION":
			actividad.Pendiente += valorCreditos
		case "RECHAZADO":
			progreso.RechazadoEstimado += valorCreditos
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return models.ProgresoCAE{}, fmt.Errorf("recorrer créditos por solicitud: %w", err)
	}
	if err := rows.Close(); err != nil {
		return models.ProgresoCAE{}, fmt.Errorf("cerrar consulta de créditos por solicitud: %w", err)
	}

	var sumaComputable float64
	for i := range progreso.PorActividad {
		actividad := &progreso.PorActividad[i]
		actividad.Aprobado = math.Round(actividad.Aprobado*10) / 10
		actividad.Pendiente = math.Round(actividad.Pendiente*10) / 10
		actividad.Computable = math.Min(actividad.Aprobado, actividad.Tope)
		sumaComputable += actividad.Computable
		progreso.PendientesEstimado += actividad.Pendiente
	}
	progreso.TotalAprobadoSinTruncar = math.Round(sumaComputable*10) / 10
	progreso.TotalAprobado = int(math.Trunc(progreso.TotalAprobadoSinTruncar))
	progreso.Faltan = math.Max(0, float64(metaCAE-progreso.TotalAprobado))
	progreso.Porcentaje = int(math.Min(100, math.Trunc(float64(progreso.TotalAprobado)*100/metaCAE)))
	progreso.PendientesEstimado = math.Round(progreso.PendientesEstimado*10) / 10
	progreso.RechazadoEstimado = math.Round(progreso.RechazadoEstimado*10) / 10
	return progreso, nil
}
