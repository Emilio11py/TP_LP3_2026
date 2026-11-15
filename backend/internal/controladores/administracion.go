// Archivo administracion.go
// Expone los resumenes, filtros y seguimientos usados por la vista administrativa.
package controladores

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"sistema-cae/internal/modelos"
	"sistema-cae/internal/servicios"
)

var estadosSolicitud = map[string]bool{
	"PENDIENTE": true, "EN_REVISION": true, "APROBADO": true, "RECHAZADO": true,
}

// agregarFiltrosAdministrativos valida y aplica los filtros de solicitudes de revisores.
func agregarFiltrosAdministrativos(
	r *http.Request,
	condiciones *[]string,
	argumentos *[]interface{},
) error {
	valores := r.URL.Query()
	if estado := strings.TrimSpace(valores.Get("estado")); estado != "" {
		if err := agregarFiltroEstados(estado, condiciones, argumentos); err != nil {
			return err
		}
	}
	if actividad := strings.TrimSpace(valores.Get("id_actividad")); actividad != "" {
		id, err := strconv.Atoi(actividad)
		if err != nil || id < 1 || id > 8 {
			return fmt.Errorf("el ID de actividad debe estar entre 1 y 8")
		}
		*condiciones = append(*condiciones, "s.ID_ACTIVIDAD = ?")
		*argumentos = append(*argumentos, id)
	}
	if carrera := strings.TrimSpace(valores.Get("carrera")); carrera != "" {
		*condiciones = append(*condiciones, "d.CARRERA = ?")
		*argumentos = append(*argumentos, carrera)
	}
	if buscar := strings.TrimSpace(valores.Get("buscar")); buscar != "" {
		patron := "%" + escaparPatronLike(textoSinAcentos(buscar)) + "%"
		campos := []string{
			"u.NOMBRES", "u.APELLIDOS", "CAST(u.NRO_CEDULA AS TEXT)",
			"u.CODIGO_MATRICULA", "(u.NOMBRES || ' ' || u.APELLIDOS)",
		}
		coincidencias := make([]string, 0, len(campos))
		for _, campo := range campos {
			coincidencias = append(coincidencias, expresionSQLSinAcentos(campo)+` LIKE ? ESCAPE '\'`)
			*argumentos = append(*argumentos, patron)
		}
		*condiciones = append(*condiciones, "("+strings.Join(coincidencias, " OR ")+")")
	}
	desde := strings.TrimSpace(valores.Get("desde"))
	hasta := strings.TrimSpace(valores.Get("hasta"))
	if desde != "" {
		if _, err := time.Parse("2006-01-02", desde); err != nil {
			return fmt.Errorf("la fecha desde debe tener formato AAAA-MM-DD")
		}
		*condiciones = append(*condiciones, "substr(CAST(s.FECHA_SOLICITUD AS TEXT), 1, 10) >= ?")
		*argumentos = append(*argumentos, desde)
	}
	if hasta != "" {
		if _, err := time.Parse("2006-01-02", hasta); err != nil {
			return fmt.Errorf("la fecha hasta debe tener formato AAAA-MM-DD")
		}
		*condiciones = append(*condiciones, "substr(CAST(s.FECHA_SOLICITUD AS TEXT), 1, 10) <= ?")
		*argumentos = append(*argumentos, hasta)
	}
	if desde != "" && hasta != "" && desde > hasta {
		return fmt.Errorf("la fecha desde no puede ser posterior a hasta")
	}
	if idUsuario := strings.TrimSpace(valores.Get("id_usuario")); idUsuario != "" {
		id, err := strconv.Atoi(idUsuario)
		if err != nil || id <= 0 {
			return fmt.Errorf("el ID del alumno no es válido")
		}
		*condiciones = append(*condiciones, "s.ID_USUARIO_SOLICITA = ?")
		*argumentos = append(*argumentos, id)
	}
	return nil
}

func agregarFiltroEstados(valor string, condiciones *[]string, argumentos *[]interface{}) error {
	estados := strings.Split(valor, ",")
	placeholders := make([]string, 0, len(estados))
	for _, estado := range estados {
		estado = strings.ToUpper(strings.TrimSpace(estado))
		if estado == "" || !estadosSolicitud[estado] {
			return fmt.Errorf("el filtro estado contiene un valor no válido")
		}
		placeholders = append(placeholders, "?")
		*argumentos = append(*argumentos, estado)
	}
	if len(placeholders) > 0 {
		*condiciones = append(*condiciones,
			"UPPER(TRIM(s.ESTADO_SOLICITUD)) IN ("+strings.Join(placeholders, ",")+")")
	}
	return nil
}

// listarHistorialSolicitud devuelve los cambios visibles para el revisor o el alumno propietario.
func (a *Aplicacion) listarHistorialSolicitud(w http.ResponseWriter, r *http.Request) {
	usuario, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	id, valid := obtenerIDDeRuta(r)
	if !valid {
		escribirError(w, http.StatusBadRequest, "ID de solicitud inválido")
		return
	}
	consultaAcceso := "SELECT 1 FROM SOLICITUDES_CAES WHERE ID_SOLICITUD_CAE = ?"
	argumentosAcceso := []interface{}{id}
	if !esRevisor(usuario.RoleAcceso) {
		consultaAcceso += " AND ID_USUARIO_SOLICITA = ?"
		argumentosAcceso = append(argumentosAcceso, usuario.IDUsuario)
	}
	var existe int
	err := a.DB.QueryRowContext(r.Context(), consultaAcceso, argumentosAcceso...).Scan(&existe)
	if errors.Is(err, sql.ErrNoRows) {
		escribirError(w, http.StatusNotFound, "Solicitud no encontrada")
		return
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar el acceso a la solicitud")
		return
	}
	rows, err := a.DB.QueryContext(r.Context(), `
		SELECT substr(CAST(h.FECHA_HORA AS TEXT), 1, 19), h.ESTADO_ANTERIOR,
		       h.ESTADO_NUEVO, COALESCE(h.OBSERVACION, ''),
		       u.NOMBRES || ' ' || u.APELLIDOS, u.ROLE_ACCESO
		FROM HISTORIAL_SOLICITUDES_CAES h
		JOIN USUARIOS u ON u.ID_USUARIO = h.ID_USUARIO
		WHERE h.ID_SOLICITUD_CAE = ?
		ORDER BY h.FECHA_HORA, h.ID_HISTORIAL
	`, id)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar el historial")
		return
	}
	defer rows.Close()
	historial := make([]modelos.HistorialSolicitud, 0)
	for rows.Next() {
		var item modelos.HistorialSolicitud
		var anterior sql.NullString
		if err := rows.Scan(
			&item.FechaHora, &anterior, &item.EstadoNuevo, &item.Observacion,
			&item.NombreUsuario, &item.RolUsuario,
		); err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudo leer el historial")
			return
		}
		if anterior.Valid {
			item.EstadoAnterior = &anterior.String
		}
		historial = append(historial, item)
	}
	if err := rows.Err(); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo leer el historial")
		return
	}
	escribirJSON(w, http.StatusOK, historial)
}

// obtenerResumenAdministrativo devuelve los totales visibles a los revisores.
func (a *Aplicacion) obtenerResumenAdministrativo(w http.ResponseWriter, r *http.Request) {
	usuario, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	if !esRevisor(usuario.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "Solo los revisores pueden consultar el resumen administrativo")
		return
	}
	var resumen modelos.ResumenAdministrativo
	err := a.DB.QueryRowContext(r.Context(), `
		SELECT
			COALESCE(SUM(CASE WHEN UPPER(TRIM(ESTADO_SOLICITUD)) = 'PENDIENTE' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN UPPER(TRIM(ESTADO_SOLICITUD)) = 'EN_REVISION' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN UPPER(TRIM(ESTADO_SOLICITUD)) = 'APROBADO' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN UPPER(TRIM(ESTADO_SOLICITUD)) = 'RECHAZADO' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN substr(CAST(FECHA_SOLICITUD AS TEXT), 1, 10) = ? THEN 1 ELSE 0 END), 0)
		FROM SOLICITUDES_CAES
	`, time.Now().Format("2006-01-02")).Scan(
		&resumen.Pendientes, &resumen.EnRevision, &resumen.Aprobadas,
		&resumen.Rechazadas, &resumen.SolicitudesHoy,
	)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar el resumen de solicitudes")
		return
	}
	if err := a.DB.QueryRowContext(r.Context(), `
		SELECT COUNT(*) FROM USUARIOS
		WHERE ACTIVO = 1 AND LOWER(TRIM(ROLE_ACCESO)) = 'estudiante'
	`).Scan(&resumen.AlumnosActivos); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar la cantidad de alumnos activos")
		return
	}
	alumnos, err := a.consultarSeguimiento(r, "", "", false)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo calcular el progreso de los alumnos")
		return
	}
	for _, alumno := range alumnos {
		if alumno.Cumplido {
			resumen.AlumnosCumplieron++
		}
	}
	escribirJSON(w, http.StatusOK, resumen)
}

// listarSeguimientoAdministrativo muestra el progreso de los alumnos activos sin consultas N+1.
func (a *Aplicacion) listarSeguimientoAdministrativo(w http.ResponseWriter, r *http.Request) {
	usuario, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	if !esRevisor(usuario.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "Solo los revisores pueden consultar el seguimiento")
		return
	}
	alumnos, err := a.consultarSeguimiento(
		r, strings.TrimSpace(r.URL.Query().Get("buscar")),
		strings.TrimSpace(r.URL.Query().Get("carrera")),
		r.URL.Query().Get("solo_pendientes") == "1",
	)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar el seguimiento de alumnos")
		return
	}
	escribirJSON(w, http.StatusOK, alumnos)
}

func (a *Aplicacion) consultarSeguimiento(
	r *http.Request,
	buscar string,
	carrera string,
	soloPendientes bool,
) ([]modelos.SeguimientoAlumno, error) {
	condiciones := []string{"u.ACTIVO = 1", "LOWER(TRIM(u.ROLE_ACCESO)) = 'estudiante'"}
	argumentos := make([]interface{}, 0)
	if buscar != "" {
		patron := "%" + escaparPatronLike(textoSinAcentos(buscar)) + "%"
		campos := []string{
			"u.NOMBRES", "u.APELLIDOS", "CAST(u.NRO_CEDULA AS TEXT)",
			"u.CODIGO_MATRICULA", "(u.NOMBRES || ' ' || u.APELLIDOS)",
		}
		coincidencias := make([]string, 0, len(campos))
		for _, campo := range campos {
			coincidencias = append(coincidencias, expresionSQLSinAcentos(campo)+` LIKE ? ESCAPE '\'`)
			argumentos = append(argumentos, patron)
		}
		condiciones = append(condiciones, "("+strings.Join(coincidencias, " OR ")+")")
	}
	if carrera != "" {
		condiciones = append(condiciones, "u.CARRERA = ?")
		argumentos = append(argumentos, carrera)
	}
	query := `
		SELECT u.ID_USUARIO, u.NOMBRES, u.APELLIDOS, u.NRO_CEDULA,
		       u.CODIGO_MATRICULA, u.CARRERA,
		       s.ID_ACTIVIDAD, COALESCE(s.ESTADO_SOLICITUD, ''),
		       d.CREDITOS_CALCULADOS, d.CREDITOS_RECONOCIDOS,
		       COALESCE(d.CARGA_HORARIA_EN_MINUTOS, 0), COALESCE(d.ORGANIZADOR, ''),
		       COALESCE(d.SEMANAS, 0), COALESCE(d.HORAS_SEMANALES, 0)
		FROM USUARIOS u
		LEFT JOIN SOLICITUDES_CAES s ON s.ID_USUARIO_SOLICITA = u.ID_USUARIO
		LEFT JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE ` + strings.Join(condiciones, " AND ") + `
		ORDER BY u.APELLIDOS COLLATE NOCASE, u.NOMBRES COLLATE NOCASE,
		         s.FECHA_SOLICITUD, s.HORA_SOLICITUD
	`
	rows, err := a.DB.QueryContext(r.Context(), query, argumentos...)
	if err != nil {
		return nil, err
	}
	type alumnoAgrupado struct {
		alumno modelos.SeguimientoAlumno
		filas  []servicios.FilaProgreso
	}
	agrupados := make(map[int]*alumnoAgrupado)
	orden := make([]int, 0)
	for rows.Next() {
		var id int
		var alumno modelos.SeguimientoAlumno
		var idActividad sql.NullInt64
		var estado string
		var calculados, reconocidos sql.NullFloat64
		var minutos, semanas int
		var organizador string
		var horasSemanales float64
		if err := rows.Scan(
			&id, &alumno.Nombres, &alumno.Apellidos, &alumno.NroCedula,
			&alumno.CodigoMatricula, &alumno.Carrera, &idActividad, &estado,
			&calculados, &reconocidos, &minutos, &organizador, &semanas, &horasSemanales,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		grupo, existe := agrupados[id]
		if !existe {
			alumno.IDUsuario = id
			alumno.Nombre = strings.TrimSpace(alumno.Nombres + " " + alumno.Apellidos)
			alumno.PorActividad = make([]modelos.ProgresoActividad, 0)
			grupo = &alumnoAgrupado{alumno: alumno, filas: make([]servicios.FilaProgreso, 0)}
			agrupados[id] = grupo
			orden = append(orden, id)
		}
		if idActividad.Valid {
			fila := servicios.FilaProgreso{
				IDActividad:         int(idActividad.Int64),
				Estado:              estado,
				CargaHorariaMinutos: minutos,
				Organizador:         organizador,
				Semanas:             semanas,
				HorasSemanales:      horasSemanales,
			}
			if calculados.Valid {
				fila.CreditosCalculados = &calculados.Float64
			}
			if reconocidos.Valid {
				fila.CreditosReconocidos = &reconocidos.Float64
			}
			grupo.filas = append(grupo.filas, fila)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	reglas := servicios.ReglasDeActividades()
	alumnos := make([]modelos.SeguimientoAlumno, 0, len(orden))
	for _, id := range orden {
		grupo := agrupados[id]
		progreso, err := servicios.CalcularProgreso(reglas, grupo.filas)
		if err != nil {
			return nil, err
		}
		grupo.alumno.TotalAprobado = progreso.TotalAprobado
		grupo.alumno.Porcentaje = progreso.Porcentaje
		grupo.alumno.PorActividad = progreso.PorActividad
		grupo.alumno.SolicitudesPendientes =
			progreso.Solicitudes.Pendientes + progreso.Solicitudes.EnRevision
		grupo.alumno.Cumplido = progreso.TotalAprobado >= 20
		if soloPendientes && grupo.alumno.SolicitudesPendientes == 0 {
			continue
		}
		alumnos = append(alumnos, grupo.alumno)
	}
	sort.SliceStable(alumnos, func(i, j int) bool {
		if alumnos[i].SolicitudesPendientes != alumnos[j].SolicitudesPendientes {
			return alumnos[i].SolicitudesPendientes > alumnos[j].SolicitudesPendientes
		}
		return strings.ToLower(alumnos[i].Apellidos) < strings.ToLower(alumnos[j].Apellidos)
	})
	return alumnos, nil
}
