// Archivo aplicacion.go
// Define el router principal, la autenticacion por token y los endpoints REST del backend.
package controladores

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"sistema-cae/internal/modelos"
	"sistema-cae/internal/servicios"
)

// tamanoMaximoDocumento es el límite de tamaño de cada archivo adjunto (5 MB).
const tamanoMaximoDocumento = 5 << 20

type Aplicacion struct {
	DB     *sql.DB
	Origin string
	// El mutex evita que dos peticiones lean o modifiquen sesiones al mismo tiempo.
	mu sync.Mutex
	// Las sesiones se guardan en memoria mientras la API está funcionando.
	sessions map[string]sesion
}

type sesion struct {
	userID  int
	expires time.Time
}

// CrearEnrutador conecta cada ruta de la API con la función que la atiende.
func CrearEnrutador(db *sql.DB, allowedOrigin string) http.Handler {
	app := &Aplicacion{
		DB:       db,
		Origin:   allowedOrigin,
		sessions: make(map[string]sesion),
	}
	mux := http.NewServeMux()
	// Cada ruta combina el método HTTP con la dirección que usa el frontend.
	mux.HandleFunc("GET /api/health", app.verificarEstado)
	mux.HandleFunc("POST /api/auth/login", app.iniciarSesion)
	mux.HandleFunc("POST /api/auth/register", app.registrarUsuario)
	mux.HandleFunc("GET /api/auth/me", app.obtenerUsuarioActual)
	mux.HandleFunc("POST /api/auth/logout", app.cerrarSesion)
	mux.HandleFunc("GET /api/usuarios", app.listarUsuarios)
	mux.HandleFunc("POST /api/usuarios", app.crearUsuario)
	mux.HandleFunc("PUT /api/usuarios/{id}", app.modificarUsuario)
	mux.HandleFunc("DELETE /api/usuarios/{id}", app.eliminarUsuario)
	mux.HandleFunc("GET /api/usuarios/pendientes", app.listarUsuariosPendientes)
	mux.HandleFunc("PATCH /api/usuarios/pendientes/{id}/estado", app.cambiarEstadoSolicitudPendiente)
	mux.HandleFunc("GET /api/actividades", app.listarActividades)
	mux.HandleFunc("GET /api/actividades/reglas", app.listarReglasActividades)
	mux.HandleFunc("GET /api/estudiantes", app.listarEstudiantes)
	mux.HandleFunc("GET /api/progreso", app.obtenerProgreso)
	mux.HandleFunc("GET /api/solicitudes", app.listarSolicitudes)
	mux.HandleFunc("POST /api/solicitudes", app.crearSolicitud)
	mux.HandleFunc("GET /api/solicitudes/{id}", app.obtenerSolicitud)
	mux.HandleFunc("PATCH /api/solicitudes/{id}/decision", app.resolverSolicitud)
	mux.HandleFunc("PATCH /api/solicitudes/{id}/estado", app.cambiarEstadoSolicitud)
	mux.HandleFunc("GET /api/solicitudes/{id}/historial", app.listarHistorialSolicitud)
	mux.HandleFunc("GET /api/admin/resumen", app.obtenerResumenAdministrativo)
	mux.HandleFunc("GET /api/admin/seguimiento", app.listarSeguimientoAdministrativo)
	// AÑADIDO PARA EXAMEN FINAL 1 - inicio
	mux.HandleFunc("GET /api/admin/resumen-carreras", app.obtenerResumenCarreras)
	// AÑADIDO PARA EXAMEN FINAL 1 - fin
	mux.HandleFunc("GET /api/solicitudes/{id}/documentos", app.listarDocumentos)
	mux.HandleFunc("POST /api/solicitudes/{id}/documentos", app.subirDocumento)
	mux.HandleFunc("GET /api/documentos/{id}", app.descargarDocumento)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		escribirError(w, http.StatusNotFound, "Ruta no encontrada")
	})
	return app.configurarCORS(mux)
}

// configurarCORS permite las llamadas del frontend y responde las solicitudes previas del navegador.
func (a *Aplicacion) configurarCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			// Solo se aceptan peticiones de la dirección configurada para Angular.
			if origin != a.Origin {
				escribirError(w, http.StatusForbidden, "Origen no permitido")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		}
		// El navegador consulta primero qué métodos y encabezados puede usar.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// verificarEstado confirma que la API puede consultar la base de datos.
func (a *Aplicacion) verificarEstado(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.PingContext(r.Context()); err != nil {
		escribirError(w, http.StatusServiceUnavailable, "Base de datos no disponible")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]string{"estado": "ok"})
}

// iniciarSesion valida las credenciales y devuelve un token para las siguientes peticiones.
func (a *Aplicacion) iniciarSesion(w http.ResponseWriter, r *http.Request) {
	var input struct {
		NroCedula   string `json:"nro_cedula"`
		Email       string `json:"email"`
		Contrasenha string `json:"contrasenha"`
	}
	if err := decodificarJSON(w, r, &input, 1<<20); err != nil {
		escribirError(w, http.StatusBadRequest, "Solicitud de inicio de sesión inválida")
		return
	}
	nroCedula := strings.TrimSpace(input.NroCedula)
	email := strings.TrimSpace(input.Email)
	// Se permite identificarse con documento o correo, pero no con ambos a la vez.
	if (nroCedula == "") == (email == "") ||
		len(nroCedula) > 120 || len(email) > 120 ||
		input.Contrasenha == "" || len(input.Contrasenha) > 256 {
		escribirError(w, http.StatusBadRequest, "Ingrese un número de documento o email y una contraseña")
		return
	}

	var user modelos.Usuario
	var storedPassword string
	query := `
		SELECT ID_USUARIO, NRO_CEDULA, NOMBRES, APELLIDOS, CODIGO_MATRICULA,
		       EMAIL, TELEFONO_CELULAR, CONTRASENHA, ROLE_ACCESO, CARRERA, ACTIVO
		FROM USUARIOS
		WHERE LOWER(EMAIL) = LOWER(?) AND ACTIVO = 1
	`
	identifier := email
	if nroCedula != "" {
		// El mismo proceso de login acepta documento o correo como identificador.
		query = `
			SELECT ID_USUARIO, NRO_CEDULA, NOMBRES, APELLIDOS, CODIGO_MATRICULA,
			       EMAIL, TELEFONO_CELULAR, CONTRASENHA, ROLE_ACCESO, CARRERA, ACTIVO
			FROM USUARIOS
			WHERE CAST(NRO_CEDULA AS TEXT) = ? AND ACTIVO = 1
		`
		identifier = nroCedula
	}
	err := a.DB.QueryRowContext(r.Context(), query, identifier).Scan(
		&user.IDUsuario, &user.NroCedula, &user.Nombres, &user.Apellidos,
		&user.CodigoMatricula, &user.Email, &user.TelefonoCelular,
		&storedPassword, &user.RoleAcceso, &user.Carrera, &user.Activo,
	)
	if errors.Is(err, sql.ErrNoRows) {
		escribirError(w, http.StatusUnauthorized, "Credenciales incorrectas")
		return
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar el usuario")
		return
	}

	if !servicios.VerificarContrasena(input.Contrasenha, storedPassword) {
		escribirError(w, http.StatusUnauthorized, "Credenciales incorrectas")
		return
	}
	if servicios.EsHashAnterior(storedPassword) {
		// Reemplaza el hash anterior por la contraseña validada, formato que reconoce la aplicación.
		if _, err := a.DB.ExecContext(r.Context(),
			"UPDATE USUARIOS SET CONTRASENHA = ? WHERE ID_USUARIO = ? AND CONTRASENHA = ?",
			input.Contrasenha, user.IDUsuario, storedPassword,
		); err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudo actualizar la contraseña")
			return
		}
	}

	// El token aleatorio funciona como credencial en las próximas peticiones.
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo iniciar la sesión")
		return
	}
	token := hex.EncodeToString(tokenBytes)
	a.mu.Lock()
	// Se limpian sesiones vencidas para que el mapa no crezca indefinidamente.
	for existing, current := range a.sessions {
		if time.Now().After(current.expires) {
			delete(a.sessions, existing)
		}
	}
	a.sessions[token] = sesion{userID: user.IDUsuario, expires: time.Now().Add(12 * time.Hour)}
	a.mu.Unlock()

	escribirJSON(w, http.StatusOK, map[string]interface{}{
		"token":   token,
		"usuario": user,
	})
}

// obtenerUsuarioActual devuelve los datos del usuario de la sesión activa.
func (a *Aplicacion) obtenerUsuarioActual(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if ok {
		escribirJSON(w, http.StatusOK, user)
	}
}

// cerrarSesion elimina el token de la sesión actual.
func (a *Aplicacion) cerrarSesion(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.obtenerUsuarioAutenticado(w, r); !ok {
		return
	}
	token := obtenerTokenAutorizacion(r)
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// listarActividades devuelve las actividades habilitadas para los usuarios autenticados.
func (a *Aplicacion) listarActividades(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.obtenerUsuarioAutenticado(w, r); !ok {
		return
	}
	// Se filtran las actividades inactivas para que no puedan usarse en solicitudes nuevas.
	rows, err := a.DB.QueryContext(r.Context(), `
		SELECT ID_ACTIVIDAD, NOMBRE_ACTIVIDAD, ACTIVO
		FROM ACTIVIDADES
		WHERE ACTIVO = 1
		ORDER BY NOMBRE_ACTIVIDAD
	`)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron consultar las actividades")
		return
	}
	defer rows.Close()

	activities := make([]modelos.Actividad, 0)
	for rows.Next() {
		// Cada fila de SQLite se convierte en el modelo que el frontend recibe como JSON.
		var activity modelos.Actividad
		if err := rows.Scan(&activity.IDActividad, &activity.NombreActividad, &activity.Activo); err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudieron leer las actividades")
			return
		}
		activities = append(activities, activity)
	}
	if err := rows.Err(); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron leer las actividades")
		return
	}
	escribirJSON(w, http.StatusOK, activities)
}

// listarSolicitudes devuelve todas las solicitudes a revisores y las propias a estudiantes.
func (a *Aplicacion) listarSolicitudes(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	condiciones := make([]string, 0)
	args := []interface{}{}
	if !esRevisor(user.RoleAcceso) {
		condiciones = append(condiciones, "s.ID_USUARIO_SOLICITA = ?")
		args = append(args, user.IDUsuario)
	} else {
		if err := agregarFiltrosAdministrativos(r, &condiciones, &args); err != nil {
			escribirError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if estado := strings.TrimSpace(r.URL.Query().Get("estado")); estado != "" && !esRevisor(user.RoleAcceso) {
		if err := agregarFiltroEstados(estado, &condiciones, &args); err != nil {
			escribirError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	query := consultaSolicitudes
	if len(condiciones) > 0 {
		query += " WHERE " + strings.Join(condiciones, " AND ")
	}
	if esRevisor(user.RoleAcceso) {
		query += ` ORDER BY CASE WHEN UPPER(s.ESTADO_SOLICITUD) IN ('PENDIENTE', 'EN_REVISION') THEN 0 ELSE 1 END,
			CASE WHEN UPPER(s.ESTADO_SOLICITUD) IN ('PENDIENTE', 'EN_REVISION')
				THEN s.FECHA_SOLICITUD || ' ' || s.HORA_SOLICITUD END ASC,
			CASE WHEN UPPER(s.ESTADO_SOLICITUD) NOT IN ('PENDIENTE', 'EN_REVISION')
				THEN s.FECHA_SOLICITUD || ' ' || s.HORA_SOLICITUD END DESC`
	} else {
		query += " ORDER BY s.ID_SOLICITUD_CAE DESC"
	}
	requests, err := a.consultarSolicitudes(r, query, args...)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron consultar las solicitudes")
		return
	}
	escribirJSON(w, http.StatusOK, requests)
}

// obtenerSolicitud busca una solicitud y comprueba que el usuario pueda verla.
func (a *Aplicacion) obtenerSolicitud(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	id, valid := obtenerIDDeRuta(r)
	if !valid {
		escribirError(w, http.StatusBadRequest, "ID de solicitud inválido")
		return
	}
	query := consultaSolicitudes + " WHERE s.ID_SOLICITUD_CAE = ?"
	args := []interface{}{id}
	if !esRevisor(user.RoleAcceso) {
		// Se filtra también por propietario para impedir consultar solicitudes ajenas.
		query += " AND s.ID_USUARIO_SOLICITA = ?"
		args = append(args, user.IDUsuario)
	}
	requests, err := a.consultarSolicitudes(r, query, args...)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar la solicitud")
		return
	}
	if len(requests) == 0 {
		escribirError(w, http.StatusNotFound, "Solicitud no encontrada")
		return
	}
	escribirJSON(w, http.StatusOK, requests[0])
}

// crearSolicitud valida los datos y guarda una nueva solicitud con estado pendiente.
func (a *Aplicacion) crearSolicitud(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	esEstudianteSolicitante := esEstudiante(user.RoleAcceso)
	if !esEstudianteSolicitante && !esRevisor(user.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "No tiene permisos para crear solicitudes")
		return
	}
	var input struct {
		IDActividad          int             `json:"id_actividad"`
		FechaActividad       string          `json:"fecha_actividad"`
		NombreActividad      string          `json:"nombre_actividad"`
		CargaHorariaMinutos  int             `json:"carga_horaria_en_minutos"`
		Horas                float64         `json:"horas"`
		Organizador          string          `json:"organizador"`
		Materia              string          `json:"materia"`
		Semanas              int             `json:"semanas"`
		HorasSemanales       float64         `json:"horas_semanales"`
		Carrera              string          `json:"carrera"`
		IDUsuarioSolicitante json.RawMessage `json:"id_usuario_solicitante"`
	}
	if err := decodificarJSON(w, r, &input, 1<<20); err != nil {
		escribirError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	input.NombreActividad = strings.TrimSpace(input.NombreActividad)
	input.Materia = strings.TrimSpace(input.Materia)
	input.Organizador = strings.ToUpper(strings.TrimSpace(input.Organizador))
	input.Carrera = strings.TrimSpace(input.Carrera)
	if input.Carrera != "Ing. Informática" && input.Carrera != "Ing. Química" && input.Carrera != "Ing. Industrial" {
		escribirError(w, http.StatusBadRequest, "La carrera debe ser Ing. Informática, Ing. Química o Ing. Industrial")
		return
	}
	idUsuarioSolicita := user.IDUsuario
	if esEstudianteSolicitante {
		if input.IDUsuarioSolicitante != nil {
			escribirError(w, http.StatusForbidden, "Los estudiantes solo pueden crear solicitudes para sí mismos")
			return
		}
	} else {
		if len(input.IDUsuarioSolicitante) == 0 || string(input.IDUsuarioSolicitante) == "null" {
			escribirError(w, http.StatusBadRequest, "El ID del estudiante destinatario es obligatorio")
			return
		}
		var idDestinatario int
		if err := json.Unmarshal(input.IDUsuarioSolicitante, &idDestinatario); err != nil || idDestinatario <= 0 {
			escribirError(w, http.StatusBadRequest, "El ID del estudiante destinatario es inválido")
			return
		}
		var role string
		err := a.DB.QueryRowContext(r.Context(),
			"SELECT ROLE_ACCESO FROM USUARIOS WHERE ID_USUARIO = ? AND ACTIVO = 1",
			idDestinatario,
		).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !esEstudiante(role)) {
			escribirError(w, http.StatusBadRequest, "El usuario indicado no es un estudiante activo")
			return
		}
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudo validar el estudiante destinatario")
			return
		}
		idUsuarioSolicita = idDestinatario
	}
	if input.IDActividad < 1 || input.IDActividad > 8 {
		escribirError(w, http.StatusBadRequest, "La actividad debe estar entre los ID 1 y 8")
		return
	}
	if input.IDActividad == 1 || input.IDActividad == 4 {
		if input.Materia == "" || len(input.Materia) > 120 || input.Semanas <= 0 ||
			input.HorasSemanales <= 0 || math.IsNaN(input.HorasSemanales) || math.IsInf(input.HorasSemanales, 0) {
			escribirError(w, http.StatusBadRequest, "Materia, semanas y horas semanales mayores a cero son obligatorias")
			return
		}
		if input.NombreActividad == "" {
			input.NombreActividad = input.Materia
		}
	} else if input.NombreActividad == "" || len(input.NombreActividad) > 256 {
		escribirError(w, http.StatusBadRequest, "El nombre de la actividad es obligatorio y no puede superar 256 caracteres")
		return
	}
	if input.IDActividad != 3 && input.Organizador != "" {
		escribirError(w, http.StatusBadRequest, "El organizador solo corresponde a conferencias")
		return
	}
	if input.IDActividad == 3 && input.Organizador != "FCYT" && input.Organizador != "UC_OTRAS" && input.Organizador != "EXTERNO" {
		escribirError(w, http.StatusBadRequest, "El organizador de la conferencia es obligatorio (FCYT, UC_OTRAS o EXTERNO)")
		return
	}
	if input.FechaActividad == "" {
		// Si no se indicó una fecha, se usa la fecha de hoy.
		input.FechaActividad = time.Now().Format("2006-01-02")
	}
	fecha, err := time.Parse("2006-01-02", input.FechaActividad)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "La fecha de actividad debe tener formato AAAA-MM-DD")
		return
	}
	input.FechaActividad = fecha.Format("2006-01-02")

	horas := input.Horas
	if input.IDActividad == 1 || input.IDActividad == 4 {
		horas = input.HorasSemanales
	} else if horas <= 0 && input.CargaHorariaMinutos > 0 {
		horas = float64(input.CargaHorariaMinutos) / 60
	}
	creditos, err := servicios.CalcularCreditos(input.IDActividad, servicios.DatosCalculo{
		Horas:          horas,
		Organizador:    input.Organizador,
		Semanas:        input.Semanas,
		HorasSemanales: input.HorasSemanales,
	})
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	cargaHoraria := input.CargaHorariaMinutos
	if input.IDActividad == 1 || input.IDActividad == 4 {
		minutos := float64(input.Semanas) * input.HorasSemanales * 60
		if math.IsInf(minutos, 0) || minutos > float64(int(^uint(0)>>1)) {
			escribirError(w, http.StatusBadRequest, "La carga horaria excede el máximo permitido")
			return
		}
		cargaHoraria = int(math.Round(minutos))
	} else if input.Horas > 0 || cargaHoraria <= 0 {
		minutos := horas * 60
		if math.IsInf(minutos, 0) || minutos > float64(int(^uint(0)>>1)) {
			escribirError(w, http.StatusBadRequest, "La carga horaria excede el máximo permitido")
			return
		}
		cargaHoraria = int(math.Round(minutos))
	}
	if cargaHoraria <= 0 {
		escribirError(w, http.StatusBadRequest, "La carga horaria debe ser mayor a cero")
		return
	}

	var active int
	err = a.DB.QueryRowContext(r.Context(),
		"SELECT ACTIVO FROM ACTIVIDADES WHERE ID_ACTIVIDAD = ?", input.IDActividad,
	).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && active != 1) {
		escribirError(w, http.StatusBadRequest, "La actividad seleccionada no existe o está inactiva")
		return
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar la actividad")
		return
	}

	// La cabecera y el detalle se guardan juntos para evitar solicitudes incompletas.
	now := time.Now()
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo iniciar la transacción")
		return
	}
	rowsDuplicados, err := tx.QueryContext(r.Context(), `
		SELECT COALESCE(NULLIF(trim(d.MATERIA), ''), d.ACTIVIDAD), d.FECHA_ACTIVIDAD
		FROM SOLICITUDES_CAES s
		JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE s.ID_USUARIO_SOLICITA = ? AND s.ID_ACTIVIDAD = ?
		  AND UPPER(s.ESTADO_SOLICITUD) <> 'RECHAZADO'
	`, idUsuarioSolicita, input.IDActividad)
	if err != nil {
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudo comprobar si la solicitud está duplicada")
		return
	}
	nombreParaDuplicado := input.NombreActividad
	esActividadPorMateria := input.IDActividad == 1 || input.IDActividad == 4
	if esActividadPorMateria {
		nombreParaDuplicado = input.Materia
	}
	duplicada := false
	for rowsDuplicados.Next() {
		var nombreExistente, fechaExistente string
		if err := rowsDuplicados.Scan(&nombreExistente, &fechaExistente); err != nil {
			_ = rowsDuplicados.Close()
			_ = tx.Rollback()
			escribirError(w, http.StatusInternalServerError, "No se pudo leer una solicitud existente")
			return
		}
		mismoNombre := strings.EqualFold(strings.TrimSpace(nombreExistente), nombreParaDuplicado)
		mismaFecha := esActividadPorMateria ||
			(len(fechaExistente) >= len(input.FechaActividad) &&
				fechaExistente[:len(input.FechaActividad)] == input.FechaActividad)
		if mismoNombre && mismaFecha {
			duplicada = true
			break
		}
	}
	if err := rowsDuplicados.Err(); err != nil {
		_ = rowsDuplicados.Close()
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudieron leer las solicitudes existentes")
		return
	}
	if err := rowsDuplicados.Close(); err != nil {
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudo cerrar la consulta de solicitudes existentes")
		return
	}
	if duplicada {
		_ = tx.Rollback()
		escribirError(w, http.StatusConflict, "Ya existe una solicitud no rechazada para esta actividad, nombre o materia y fecha")
		return
	}
	result, err := tx.ExecContext(r.Context(), `
		INSERT INTO SOLICITUDES_CAES
			(FECHA_SOLICITUD, HORA_SOLICITUD, ID_ACTIVIDAD, ID_USUARIO_SOLICITA, ESTADO_SOLICITUD, ID_USUARIO_CARGA)
		VALUES (?, ?, ?, ?, 'PENDIENTE', ?)
	`, now.Format("2006-01-02"), now.Format("15:04:05"), input.IDActividad, idUsuarioSolicita, user.IDUsuario)
	if err != nil {
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudo crear la solicitud")
		return
	}
	requestID, err := result.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudo obtener el ID de la solicitud")
		return
	}
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO DETALLE_SOLICITUDES_CAES
			(ID_SOLICITUD_CAE, FECHA_ACTIVIDAD, ACTIVIDAD, CARGA_HORARIA_EN_MINUTOS,
			 CREDITOS_CALCULADOS, ORGANIZADOR, MATERIA, SEMANAS, HORAS_SEMANALES, CARRERA)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, requestID, input.FechaActividad, input.NombreActividad, cargaHoraria, creditos,
		input.Organizador, input.Materia, input.Semanas, input.HorasSemanales, input.Carrera)
	if err != nil {
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudo guardar el detalle de la solicitud")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO HISTORIAL_SOLICITUDES_CAES
			(ID_SOLICITUD_CAE, ESTADO_ANTERIOR, ESTADO_NUEVO, ID_USUARIO, FECHA_HORA)
		VALUES (?, NULL, 'PENDIENTE', ?, ?)
	`, requestID, user.IDUsuario, now.Format("2006-01-02 15:04:05")); err != nil {
		_ = tx.Rollback()
		escribirError(w, http.StatusInternalServerError, "No se pudo guardar el historial de la solicitud")
		return
	}
	if err := tx.Commit(); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo confirmar la solicitud")
		return
	}
	escribirJSON(w, http.StatusCreated, map[string]int64{"id_solicitud_cae": requestID})
}

// resolverSolicitud permite a un revisor aprobar o rechazar una solicitud pendiente.
func (a *Aplicacion) resolverSolicitud(w http.ResponseWriter, r *http.Request) {
	usuario, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	if !esRevisor(usuario.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "No tenés permisos para resolver solicitudes")
		return
	}
	var input estadoSolicitudEntrada
	if err := decodificarJSON(w, r, &input, 1<<20); err != nil {
		escribirError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if input.Estado == "" {
		input.Estado = input.EstadoSolicitud
	}
	_, status, message := a.actualizarEstadoSolicitud(r, usuario, input)
	if message != "" {
		escribirError(w, status, message)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listarDocumentos muestra los archivos asociados a una solicitud accesible.
func (a *Aplicacion) listarDocumentos(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	requestID, valid := obtenerIDDeRuta(r)
	if !valid {
		escribirError(w, http.StatusBadRequest, "ID de solicitud inválido")
		return
	}
	allowed, err := a.puedeAccederSolicitud(r, user, requestID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar el acceso a la solicitud")
		return
	}
	if !allowed {
		escribirError(w, http.StatusNotFound, "Solicitud no encontrada")
		return
	}
	rows, err := a.DB.QueryContext(r.Context(), `
		SELECT ID_DETALLE_DOC_SOLICITUD_CAE, TIPO_DOCUMENTO, IFNULL(OBSERVACIONES, '')
		FROM DETALLE_DOCUMENT_SOLICITUD_CAES
		WHERE ID_SOLICITUD_CAE = ?
		ORDER BY ID_DETALLE_DOC_SOLICITUD_CAE
	`, requestID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron consultar los documentos")
		return
	}
	defer rows.Close()
	// El listado devuelve metadatos; el contenido binario se descarga por otra ruta.
	type document struct {
		ID            int    `json:"id_documento"`
		Tipo          string `json:"tipo_documento"`
		Observaciones string `json:"observaciones"`
	}
	documents := make([]document, 0)
	for rows.Next() {
		var item document
		if err := rows.Scan(&item.ID, &item.Tipo, &item.Observaciones); err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudieron leer los documentos")
			return
		}
		documents = append(documents, item)
	}
	if err := rows.Err(); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron leer los documentos")
		return
	}
	escribirJSON(w, http.StatusOK, documents)
}

// subirDocumento valida y guarda un archivo asociado a una solicitud.
func (a *Aplicacion) subirDocumento(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	requestID, valid := obtenerIDDeRuta(r)
	if !valid {
		escribirError(w, http.StatusBadRequest, "ID de solicitud inválido")
		return
	}
	allowed, err := a.puedeAccederSolicitud(r, user, requestID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar el acceso a la solicitud")
		return
	}
	if !allowed {
		escribirError(w, http.StatusNotFound, "Solicitud no encontrada")
		return
	}
	if r.ContentLength > tamanoMaximoDocumento+(1<<20) {
		escribirError(w, http.StatusRequestEntityTooLarge, "El documento supera el límite de 5 MB")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, tamanoMaximoDocumento+(1<<20))
	if err := r.ParseMultipartForm(tamanoMaximoDocumento); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			escribirError(w, http.StatusRequestEntityTooLarge, "El documento supera el límite de 5 MB")
			return
		}
		escribirError(w, http.StatusBadRequest, "Formulario de documento inválido o demasiado grande")
		return
	}
	defer r.MultipartForm.RemoveAll()
	// Se lee como máximo un byte más que el límite para detectar archivos demasiado grandes.
	file, _, err := r.FormFile("documento")
	if err != nil {
		escribirError(w, http.StatusBadRequest, "Falta el archivo en el campo documento")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, tamanoMaximoDocumento+1))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "No se pudo leer el documento")
		return
	}
	if len(data) == 0 || len(data) > tamanoMaximoDocumento {
		escribirError(w, http.StatusRequestEntityTooLarge, "El documento debe pesar entre 1 byte y 5 MB")
		return
	}
	documentType := strings.TrimSpace(r.FormValue("tipo_documento"))
	observations := strings.TrimSpace(r.FormValue("observaciones"))
	if documentType == "" || len(documentType) > 32 || len(observations) > 180 {
		escribirError(w, http.StatusBadRequest, "Tipo de documento obligatorio (máximo 32 caracteres) y observaciones de hasta 180 caracteres")
		return
	}
	// Se guarda el contenido binario junto con su tipo y la solicitud relacionada.
	result, err := a.DB.ExecContext(r.Context(), `
		INSERT INTO DETALLE_DOCUMENT_SOLICITUD_CAES
			(ID_SOLICITUD_CAE, DOCUMENTO, TIPO_DOCUMENTO, OBSERVACIONES)
		VALUES (?, ?, ?, ?)
	`, requestID, data, documentType, observations)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo guardar el documento")
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo obtener el ID del documento")
		return
	}
	escribirJSON(w, http.StatusCreated, map[string]int64{"id_documento": id})
}

// descargarDocumento entrega un archivo si el usuario puede acceder a su solicitud.
func (a *Aplicacion) descargarDocumento(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	id, valid := obtenerIDDeRuta(r)
	if !valid {
		escribirError(w, http.StatusBadRequest, "ID de documento inválido")
		return
	}
	var requestID int
	var data []byte
	err := a.DB.QueryRowContext(r.Context(), `
		SELECT d.ID_SOLICITUD_CAE, d.DOCUMENTO
		FROM DETALLE_DOCUMENT_SOLICITUD_CAES d
		WHERE d.ID_DETALLE_DOC_SOLICITUD_CAE = ?
	`, id).Scan(&requestID, &data)
	if errors.Is(err, sql.ErrNoRows) {
		escribirError(w, http.StatusNotFound, "Documento no encontrado")
		return
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo consultar el documento")
		return
	}
	allowed, err := a.puedeAccederSolicitud(r, user, requestID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar el acceso al documento")
		return
	}
	if !allowed {
		escribirError(w, http.StatusNotFound, "Documento no encontrado")
		return
	}
	tipoContenido := http.DetectContentType(data)
	w.Header().Set("Content-Type", tipoContenido)
	disposicion := "attachment"
	if r.URL.Query().Get("ver") == "1" {
		disposicion = "inline"
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="documento-%d"`, disposicion, id))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// obtenerUsuarioAutenticado valida el token y carga el usuario que lo utiliza.
func (a *Aplicacion) obtenerUsuarioAutenticado(w http.ResponseWriter, r *http.Request) (modelos.Usuario, bool) {
	token := obtenerTokenAutorizacion(r)
	if token == "" {
		escribirError(w, http.StatusUnauthorized, "Se requiere autenticación")
		return modelos.Usuario{}, false
	}
	a.mu.Lock()
	// El mapa no es seguro para concurrencia, por eso se consulta bajo el mutex.
	current, exists := a.sessions[token]
	if exists && time.Now().After(current.expires) {
		// Un token vencido se borra al detectarlo y deja de ser válido inmediatamente.
		delete(a.sessions, token)
		exists = false
	}
	a.mu.Unlock()
	if !exists {
		escribirError(w, http.StatusUnauthorized, "La sesión expiró o no es válida")
		return modelos.Usuario{}, false
	}
	var user modelos.Usuario
	// Se vuelve a leer el usuario para reconocer cambios de rol o desactivaciones recientes.
	err := a.DB.QueryRowContext(r.Context(), `
		SELECT ID_USUARIO, NRO_CEDULA, NOMBRES, APELLIDOS, CODIGO_MATRICULA,
		       EMAIL, TELEFONO_CELULAR, ROLE_ACCESO, CARRERA, ACTIVO
		FROM USUARIOS WHERE ID_USUARIO = ? AND ACTIVO = 1
	`, current.userID).Scan(
		&user.IDUsuario, &user.NroCedula, &user.Nombres, &user.Apellidos,
		&user.CodigoMatricula, &user.Email, &user.TelefonoCelular,
		&user.RoleAcceso, &user.Carrera, &user.Activo,
	)
	if errors.Is(err, sql.ErrNoRows) {
		// Si la cuenta fue desactivada, también se revoca su token en memoria.
		a.mu.Lock()
		delete(a.sessions, token)
		a.mu.Unlock()
		escribirError(w, http.StatusUnauthorized, "El usuario ya no está activo")
		return modelos.Usuario{}, false
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo validar la sesión")
		return modelos.Usuario{}, false
	}
	return user, true
}

// puedeAccederSolicitud comprueba que la solicitud pertenezca al usuario o que este sea revisor.
func (a *Aplicacion) puedeAccederSolicitud(r *http.Request, user modelos.Usuario, requestID int) (bool, error) {
	query := "SELECT 1 FROM SOLICITUDES_CAES WHERE ID_SOLICITUD_CAE = ?"
	args := []interface{}{requestID}
	if !esRevisor(user.RoleAcceso) {
		// El ID del propietario se agrega a la consulta para limitar el acceso del estudiante.
		query += " AND ID_USUARIO_SOLICITA = ?"
		args = append(args, user.IDUsuario)
	}
	var exists int
	err := a.DB.QueryRowContext(r.Context(), query, args...).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// La consulta base reúne cabecera, detalle y datos de quien envió la solicitud.
const consultaSolicitudes = `
	SELECT s.ID_SOLICITUD_CAE, substr(CAST(s.FECHA_SOLICITUD AS TEXT), 1, 10),
	       substr(CAST(s.HORA_SOLICITUD AS TEXT), 1, 5),
	       s.ID_ACTIVIDAD, s.ID_USUARIO_SOLICITA, s.ESTADO_SOLICITUD,
	       IFNULL(s.OBSERVACIONES, ''), IFNULL(d.ACTIVIDAD, ''),
	       IFNULL(d.CARGA_HORARIA_EN_MINUTOS, 0), IFNULL(d.CREDITOS_CALCULADOS, 0),
	       d.CREDITOS_RECONOCIDOS, IFNULL(d.JUSTIFICACION_AJUSTE, ''),
	       IFNULL(d.ORGANIZADOR, ''), IFNULL(d.MATERIA, ''), IFNULL(d.SEMANAS, 0),
	       IFNULL(d.HORAS_SEMANALES, 0), IFNULL(d.CARRERA, ''),
	       IFNULL(substr(CAST(d.FECHA_ACTIVIDAD AS TEXT), 1, 10), ''),
	       IFNULL(substr(CAST(s.FECHA_APROBACION_O_RECHAZO AS TEXT), 1, 10), ''),
	       IFNULL(revisor.NOMBRES || ' ' || revisor.APELLIDOS, ''),
	       IFNULL(revisor.ROLE_ACCESO, ''),
	       COALESCE(cargador.NOMBRES || ' ' || cargador.APELLIDOS, u.NOMBRES || ' ' || u.APELLIDOS, ''),
	       COALESCE(cargador.ROLE_ACCESO, u.ROLE_ACCESO, ''),
	       u.NOMBRES || ' ' || u.APELLIDOS, u.EMAIL,
	       u.NRO_CEDULA, u.CODIGO_MATRICULA, u.CARRERA
	FROM SOLICITUDES_CAES s
	LEFT JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
	JOIN USUARIOS u ON u.ID_USUARIO = s.ID_USUARIO_SOLICITA
	LEFT JOIN USUARIOS revisor ON revisor.ID_USUARIO = s.ID_USUARIO_APRUEBA_O_RECHAZA
	LEFT JOIN USUARIOS cargador
	       ON cargador.ID_USUARIO = COALESCE(s.ID_USUARIO_CARGA, s.ID_USUARIO_SOLICITA)
`

// consultarSolicitudes ejecuta la consulta y convierte sus filas en solicitudes.
func (a *Aplicacion) consultarSolicitudes(r *http.Request, query string, args ...interface{}) ([]modelos.SolicitudCAE, error) {
	return consultarSolicitudesConQuery(r.Context(), a.DB, query, args...)
}

type solicitudQueryer interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
}

func consultarSolicitudesConQuery(
	ctx context.Context,
	queryer solicitudQueryer,
	query string,
	args ...interface{},
) ([]modelos.SolicitudCAE, error) {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	requests := make([]modelos.SolicitudCAE, 0)
	for rows.Next() {
		var item modelos.SolicitudCAE
		var creditosReconocidos sql.NullFloat64
		if err := rows.Scan(
			&item.IDSolicitudCAE, &item.FechaSolicitud, &item.HoraSolicitud,
			&item.IDActividad, &item.IDUsuarioSolicita, &item.EstadoSolicitud,
			&item.Observaciones, &item.ActividadNombre, &item.CargaHorariaMinutos,
			&item.CreditosCalculados, &creditosReconocidos, &item.JustificacionAjuste,
			&item.Organizador, &item.Materia, &item.Semanas,
			&item.HorasSemanales, &item.Carrera, &item.FechaActividad, &item.FechaRevision,
			&item.RevisorNombre, &item.RevisorRol,
			&item.CargadoPorNombre, &item.CargadoPorRol,
			&item.SolicitanteNombre, &item.SolicitanteEmail, &item.SolicitanteCedula,
			&item.SolicitanteMatricula, &item.SolicitanteCarrera,
		); err != nil {
			return nil, err
		}
		if creditosReconocidos.Valid {
			item.CreditosReconocidos = &creditosReconocidos.Float64
		}
		requests = append(requests, item)
	}
	// rows.Err detecta errores que aparecieron mientras se recorrían los resultados.
	return requests, rows.Err()
}

// obtenerTokenAutorizacion extrae el token del encabezado Bearer.
func obtenerTokenAutorizacion(r *http.Request) string {
	header := strings.Fields(r.Header.Get("Authorization"))
	if len(header) != 2 || !strings.EqualFold(header[0], "Bearer") {
		return ""
	}
	return header[1]
}

// esRevisor indica si el rol puede revisar solicitudes y administrar usuarios.
func esRevisor(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "dir_academica", "dir_carrera":
		return true
	default:
		return false
	}
}

// esEstudiante indica si el rol corresponde a un estudiante.
func esEstudiante(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "estudiante")
}

// obtenerIDDeRuta lee y valida el identificador numérico incluido en la ruta.
func obtenerIDDeRuta(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	return id, err == nil && id > 0
}

// decodificarJSON lee un único objeto JSON y rechaza campos desconocidos o cuerpos grandes.
func decodificarJSON(w http.ResponseWriter, r *http.Request, destination interface{}, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	// Evita aceptar propiedades que el backend no reconoce.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra interface{}
	// También se rechaza un segundo objeto JSON en el mismo cuerpo.
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("el cuerpo debe contener un único objeto JSON")
	}
	return nil
}

// escribirJSON responde con el estado indicado y el valor convertido a JSON.
func escribirJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// escribirError envía un mensaje de error con el formato JSON usado por la API.
func escribirError(w http.ResponseWriter, status int, message string) {
	escribirJSON(w, status, map[string]string{"error": message})
}
