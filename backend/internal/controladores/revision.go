// Archivo revision.go
// Gestiona la aprobacion, rechazo, reapertura y duplicado de solicitudes.
package controladores

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"sistema-cae/internal/modelos"
	"sistema-cae/internal/servicios"
)

type estadoSolicitudEntrada struct {
	Estado              string   `json:"estado"`
	EstadoSolicitud     string   `json:"estado_solicitud"`
	Observaciones       string   `json:"observaciones"`
	CreditosReconocidos *float64 `json:"creditos_reconocidos"`
	JustificacionAjuste string   `json:"justificacion_ajuste"`
}

type solicitudParaActualizar struct {
	IDUsuarioSolicita   int
	Estado              string
	FechaActividad      string
	Actividad           string
	Materia             string
	IDActividad         int
	CargaHorariaMinutos int
	CreditosCalculados  sql.NullFloat64
	Semanas             int
	HorasSemanales      float64
	Organizador         string
}

// cambiarEstadoSolicitud permite a un revisor actualizar el estado de una solicitud.
func (a *Aplicacion) cambiarEstadoSolicitud(w http.ResponseWriter, r *http.Request) {
	usuario, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	if !esRevisor(usuario.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "No tenés permisos para cambiar solicitudes")
		return
	}
	var entrada estadoSolicitudEntrada
	if err := decodificarJSON(w, r, &entrada, 1<<20); err != nil {
		escribirError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	solicitud, status, message := a.actualizarEstadoSolicitud(r, usuario, entrada)
	if message != "" {
		escribirError(w, status, message)
		return
	}
	escribirJSON(w, http.StatusOK, solicitud)
}

func (a *Aplicacion) actualizarEstadoSolicitud(
	r *http.Request,
	usuario modelos.Usuario,
	entrada estadoSolicitudEntrada,
) (modelos.SolicitudCAE, int, string) {
	id, valid := obtenerIDDeRuta(r)
	if !valid {
		return modelos.SolicitudCAE{}, http.StatusBadRequest, "ID de solicitud inválido"
	}
	estadoNuevo := strings.ToUpper(strings.TrimSpace(entrada.Estado))
	if estadoNuevo == "" {
		estadoNuevo = strings.ToUpper(strings.TrimSpace(entrada.EstadoSolicitud))
	}
	observacion := strings.TrimSpace(entrada.Observaciones)
	justificacion := strings.TrimSpace(entrada.JustificacionAjuste)
	if !estadoSolicitudValido(estadoNuevo) {
		return modelos.SolicitudCAE{}, http.StatusBadRequest, "El estado debe ser PENDIENTE, EN_REVISION, APROBADO o RECHAZADO"
	}
	if utf8.RuneCountInString(observacion) > 256 || utf8.RuneCountInString(justificacion) > 256 {
		return modelos.SolicitudCAE{}, http.StatusBadRequest, "Las observaciones y justificaciones no pueden superar 256 caracteres"
	}
	if estadoNuevo == "RECHAZADO" && observacion == "" {
		return modelos.SolicitudCAE{}, http.StatusBadRequest, "El motivo del rechazo es obligatorio"
	}

	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo iniciar la transacción"
	}
	defer tx.Rollback()

	var solicitud solicitudParaActualizar
	var estadoOriginal string
	err = tx.QueryRowContext(r.Context(), `
		SELECT s.ID_USUARIO_SOLICITA, s.ESTADO_SOLICITUD, s.ID_ACTIVIDAD,
		       substr(CAST(d.FECHA_ACTIVIDAD AS TEXT), 1, 10), COALESCE(d.ACTIVIDAD, ''),
		       COALESCE(d.MATERIA, ''), COALESCE(d.CARGA_HORARIA_EN_MINUTOS, 0),
		       d.CREDITOS_CALCULADOS, COALESCE(d.SEMANAS, 0),
		       COALESCE(d.HORAS_SEMANALES, 0), COALESCE(d.ORGANIZADOR, '')
		FROM SOLICITUDES_CAES s
		LEFT JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE s.ID_SOLICITUD_CAE = ?
	`, id).Scan(
		&solicitud.IDUsuarioSolicita, &estadoOriginal, &solicitud.IDActividad,
		&solicitud.FechaActividad, &solicitud.Actividad, &solicitud.Materia,
		&solicitud.CargaHorariaMinutos, &solicitud.CreditosCalculados, &solicitud.Semanas,
		&solicitud.HorasSemanales, &solicitud.Organizador,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return modelos.SolicitudCAE{}, http.StatusNotFound, "Solicitud no encontrada"
	}
	if err != nil {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo consultar la solicitud"
	}
	solicitud.Estado = strings.ToUpper(strings.TrimSpace(estadoOriginal))
	reapertura := (solicitud.Estado == "APROBADO" || solicitud.Estado == "RECHAZADO") && estadoNuevo == "EN_REVISION"
	if !transicionPermitida(solicitud.Estado, estadoNuevo) {
		return modelos.SolicitudCAE{}, http.StatusConflict, "La transición de estado no está permitida"
	}
	if reapertura && observacion == "" {
		return modelos.SolicitudCAE{}, http.StatusBadRequest, "El motivo de la reapertura es obligatorio"
	}

	var creditosReconocidos float64
	if estadoNuevo == "APROBADO" {
		calculados, err := creditosSolicitud(solicitud)
		if err != nil {
			return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudieron calcular los créditos de la solicitud"
		}
		creditosReconocidos = calculados
		if entrada.CreditosReconocidos != nil {
			if *entrada.CreditosReconocidos < 0 ||
				math.IsNaN(*entrada.CreditosReconocidos) ||
				math.IsInf(*entrada.CreditosReconocidos, 0) {
				return modelos.SolicitudCAE{}, http.StatusBadRequest, "Los créditos reconocidos deben ser un número mayor o igual a cero"
			}
			creditosReconocidos = servicios.TruncarUnDecimal(*entrada.CreditosReconocidos)
		}
		regla, existe := servicios.ReglaDeActividad(solicitud.IDActividad)
		if !existe {
			return modelos.SolicitudCAE{}, http.StatusBadRequest, "La actividad de la solicitud no es válida"
		}
		tope := regla.TopeAcumulado
		if regla.TopePorSolicitud > 0 && regla.TopePorSolicitud < tope {
			tope = regla.TopePorSolicitud
		}
		if creditosReconocidos > tope {
			return modelos.SolicitudCAE{}, http.StatusBadRequest, "Los créditos reconocidos superan el tope permitido para la actividad"
		}
		if creditosReconocidos != calculados && justificacion == "" {
			return modelos.SolicitudCAE{}, http.StatusBadRequest, "La justificación del ajuste de créditos es obligatoria"
		}
		if creditosReconocidos == calculados {
			justificacion = ""
		}
	}

	if estadoNuevo == "APROBADO" {
		nombreActividad := strings.TrimSpace(solicitud.Materia)
		if nombreActividad == "" {
			nombreActividad = strings.TrimSpace(solicitud.Actividad)
		}
		var duplicada int
		err := tx.QueryRowContext(r.Context(), `
			SELECT COUNT(*)
			FROM SOLICITUDES_CAES s
			JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
			WHERE s.ID_USUARIO_SOLICITA = ? AND s.ID_ACTIVIDAD = ?
			  AND s.ID_SOLICITUD_CAE <> ? AND UPPER(TRIM(s.ESTADO_SOLICITUD)) = 'APROBADO'
			  AND LOWER(TRIM(COALESCE(NULLIF(d.MATERIA, ''), d.ACTIVIDAD))) = LOWER(?)
			  AND substr(CAST(d.FECHA_ACTIVIDAD AS TEXT), 1, 10) = ?
		`, solicitud.IDUsuarioSolicita, solicitud.IDActividad, id, nombreActividad, solicitud.FechaActividad).Scan(&duplicada)
		if err != nil {
			return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo comprobar si la actividad ya fue reconocida"
		}
		if duplicada > 0 {
			return modelos.SolicitudCAE{}, http.StatusConflict, "Esta actividad ya fue reconocida para el alumno"
		}
	}

	ahora := time.Now()
	var resultado sql.Result
	if reapertura {
		resultado, err = tx.ExecContext(r.Context(), `
			UPDATE SOLICITUDES_CAES
			SET ESTADO_SOLICITUD = ?, OBSERVACIONES = ?,
			    FECHA_APROBACION_O_RECHAZO = NULL, ID_USUARIO_APRUEBA_O_RECHAZA = NULL
			WHERE ID_SOLICITUD_CAE = ? AND ESTADO_SOLICITUD = ?
		`, estadoNuevo, observacion, id, estadoOriginal)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `
				UPDATE DETALLE_SOLICITUDES_CAES
				SET CREDITOS_RECONOCIDOS = NULL, JUSTIFICACION_AJUSTE = NULL
				WHERE ID_SOLICITUD_CAE = ?
			`, id)
		}
	} else if estadoNuevo == "APROBADO" || estadoNuevo == "RECHAZADO" {
		resultado, err = tx.ExecContext(r.Context(), `
			UPDATE SOLICITUDES_CAES
			SET ESTADO_SOLICITUD = ?, OBSERVACIONES = ?,
			    FECHA_APROBACION_O_RECHAZO = ?, ID_USUARIO_APRUEBA_O_RECHAZA = ?
			WHERE ID_SOLICITUD_CAE = ? AND ESTADO_SOLICITUD = ?
		`, estadoNuevo, observacion, ahora.Format("2006-01-02"), usuario.IDUsuario, id, estadoOriginal)
		if err == nil && estadoNuevo == "APROBADO" {
			_, err = tx.ExecContext(r.Context(), `
				UPDATE DETALLE_SOLICITUDES_CAES
				SET CREDITOS_RECONOCIDOS = ?, JUSTIFICACION_AJUSTE = ?
				WHERE ID_SOLICITUD_CAE = ?
			`, creditosReconocidos, nullSiVacio(justificacion), id)
		} else if err == nil {
			_, err = tx.ExecContext(r.Context(), `
				UPDATE DETALLE_SOLICITUDES_CAES
				SET CREDITOS_RECONOCIDOS = NULL, JUSTIFICACION_AJUSTE = NULL
				WHERE ID_SOLICITUD_CAE = ?
			`, id)
		}
	} else {
		resultado, err = tx.ExecContext(r.Context(), `
			UPDATE SOLICITUDES_CAES
			SET ESTADO_SOLICITUD = ?, OBSERVACIONES = ?
			WHERE ID_SOLICITUD_CAE = ? AND ESTADO_SOLICITUD = ?
		`, estadoNuevo, observacion, id, estadoOriginal)
	}
	if err != nil {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo actualizar la solicitud"
	}
	cambiadas, err := resultado.RowsAffected()
	if err != nil {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo confirmar el cambio de estado"
	}
	if cambiadas == 0 {
		return modelos.SolicitudCAE{}, http.StatusConflict, "La solicitud cambió mientras la revisabas; actualizá e intentá de nuevo"
	}
	observacionHistorial := nullSiVacio(observacion)
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO HISTORIAL_SOLICITUDES_CAES
			(ID_SOLICITUD_CAE, ESTADO_ANTERIOR, ESTADO_NUEVO, ID_USUARIO, FECHA_HORA, OBSERVACION)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, solicitud.Estado, estadoNuevo, usuario.IDUsuario, ahora.Format("2006-01-02 15:04:05"), observacionHistorial); err != nil {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo guardar el historial de la solicitud"
	}
	actualizada, err := consultarSolicitudesConQuery(
		r.Context(), tx, consultaSolicitudes+" WHERE s.ID_SOLICITUD_CAE = ?", id,
	)
	if err != nil || len(actualizada) != 1 {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo preparar la respuesta de la solicitud"
	}
	if err := tx.Commit(); err != nil {
		return modelos.SolicitudCAE{}, http.StatusInternalServerError, "No se pudo confirmar el cambio de estado"
	}
	return actualizada[0], http.StatusOK, ""
}

func estadoSolicitudValido(estado string) bool {
	switch estado {
	case "PENDIENTE", "EN_REVISION", "APROBADO", "RECHAZADO":
		return true
	default:
		return false
	}
}

func transicionPermitida(actual, nuevo string) bool {
	switch actual {
	case "PENDIENTE":
		return nuevo == "EN_REVISION" || nuevo == "APROBADO" || nuevo == "RECHAZADO"
	case "EN_REVISION":
		return nuevo == "PENDIENTE" || nuevo == "APROBADO" || nuevo == "RECHAZADO"
	case "APROBADO", "RECHAZADO":
		return nuevo == "EN_REVISION"
	default:
		return false
	}
}

func creditosSolicitud(solicitud solicitudParaActualizar) (float64, error) {
	if solicitud.CreditosCalculados.Valid {
		return servicios.TruncarUnDecimal(solicitud.CreditosCalculados.Float64), nil
	}
	horas := float64(solicitud.CargaHorariaMinutos) / 60
	datos := servicios.DatosCalculo{Horas: horas, Organizador: solicitud.Organizador}
	if solicitud.IDActividad == 1 || solicitud.IDActividad == 4 {
		datos.Semanas = solicitud.Semanas
		datos.HorasSemanales = solicitud.HorasSemanales
		if datos.Semanas <= 0 {
			datos.Semanas = 1
		}
		if datos.HorasSemanales <= 0 {
			datos.HorasSemanales = horas
		}
	}
	return servicios.CalcularCreditos(solicitud.IDActividad, datos)
}

func nullSiVacio(valor string) interface{} {
	if strings.TrimSpace(valor) == "" {
		return nil
	}
	return valor
}
