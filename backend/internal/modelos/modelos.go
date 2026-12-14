// Archivo modelos.go
// Define los modelos de datos compartidos entre rutas, servicios y frontend.
package modelos

// Usuario representa una cuenta; la contraseña se excluye de las respuestas JSON.
type Usuario struct {
	IDUsuario       int    `json:"id_usuario"`
	NroCedula       int    `json:"nro_cedula"`
	Nombres         string `json:"nombres"`
	Apellidos       string `json:"apellidos"`
	CodigoMatricula string `json:"codigo_matricula"`
	Email           string `json:"email"`
	TelefonoCelular string `json:"telefono_celular"`
	Contrasenha     string `json:"-"`
	RoleAcceso      string `json:"role_acceso"` // 'ESTUDIANTE', 'DIR_ACADEMICA', 'DIR_CARRERA'
	Carrera         string `json:"carrera"`
	Activo          int    `json:"activo"`
}

// EstudianteDisponible contiene los datos públicos usados para seleccionar destinatario.
type EstudianteDisponible struct {
	IDUsuario       int    `json:"id_usuario"`
	Nombres         string `json:"nombres"`
	Apellidos       string `json:"apellidos"`
	NroCedula       int    `json:"nro_cedula"`
	CodigoMatricula string `json:"codigo_matricula"`
	Carrera         string `json:"carrera"`
	Email           string `json:"email"`
}

// UsuarioPendiente guarda los datos y el estado de un registro en revisión.
type UsuarioPendiente struct {
	ID              int    `json:"id"`
	NroCedula       int    `json:"nro_cedula"`
	Nombres         string `json:"nombres"`
	Apellidos       string `json:"apellidos"`
	CodigoMatricula string `json:"codigo_matricula"`
	Email           string `json:"email"`
	TelefonoCelular string `json:"telefono_celular"`
	RoleAcceso      string `json:"role_acceso"`
	Carrera         string `json:"carrera"`
	Estado          string `json:"estado"`
	FechaSolicitud  string `json:"fecha_solicitud"`
	FechaRevision   string `json:"fecha_revision,omitempty"`
	RevisadoPor     int    `json:"revisado_por,omitempty"`
	RevisorNombre   string `json:"revisor_nombre,omitempty"`
}

// Actividad representa una categoría disponible para crear solicitudes.
type Actividad struct {
	IDActividad     int    `json:"id_actividad"`
	NombreActividad string `json:"nombre_actividad"`
	Activo          int    `json:"activo"`
}

// SolicitudCAE reúne la solicitud, su detalle y los datos básicos de quien la envió.
type SolicitudCAE struct {
	IDSolicitudCAE       int      `json:"id_solicitud_cae"`
	FechaSolicitud       string   `json:"fecha_solicitud"`
	HoraSolicitud        string   `json:"hora_solicitud"`
	IDActividad          int      `json:"id_actividad"`
	IDUsuarioSolicita    int      `json:"id_usuario_solicita"`
	EstadoSolicitud      string   `json:"estado_solicitud"`
	Observaciones        string   `json:"observaciones"`
	ActividadNombre      string   `json:"actividad_nombre,omitempty"`
	CargaHorariaMinutos  int      `json:"carga_horaria_en_minutos,omitempty"`
	CreditosCalculados   float64  `json:"creditos_calculados"`
	Organizador          string   `json:"organizador"`
	Materia              string   `json:"materia"`
	Semanas              int      `json:"semanas"`
	HorasSemanales       float64  `json:"horas_semanales"`
	Carrera              string   `json:"carrera"`
	FechaActividad       string   `json:"fecha_actividad"`
	FechaRevision        string   `json:"fecha_aprobacion_o_rechazo"`
	RevisorNombre        string   `json:"revisor_nombre"`
	RevisorRol           string   `json:"revisor_rol"`
	CargadoPorNombre     string   `json:"cargado_por_nombre"`
	CargadoPorRol        string   `json:"cargado_por_rol"`
	SolicitanteNombre    string   `json:"solicitante_nombre"`
	SolicitanteEmail     string   `json:"solicitante_email"`
	SolicitanteCedula    int      `json:"solicitante_cedula"`
	SolicitanteMatricula string   `json:"solicitante_matricula"`
	SolicitanteCarrera   string   `json:"solicitante_carrera"`
	CreditosReconocidos  *float64 `json:"creditos_reconocidos,omitempty"`
	JustificacionAjuste  string   `json:"justificacion_ajuste"`
}

// ProgresoCAE contiene el avance del estudiante y los créditos aún en revisión.
type ProgresoCAE struct {
	Meta                    int                 `json:"meta"`
	TotalAprobado           int                 `json:"total_aprobado"`
	TotalAprobadoSinTruncar float64             `json:"total_aprobado_sin_truncar"`
	Faltan                  float64             `json:"faltan"`
	Porcentaje              int                 `json:"porcentaje"`
	PendientesEstimado      float64             `json:"pendientes_estimado"`
	RechazadoEstimado       float64             `json:"rechazado_estimado"`
	PorActividad            []ProgresoActividad `json:"por_actividad"`
	Solicitudes             ConteoSolicitudes   `json:"solicitudes"`
}

// ConteoSolicitudes resume la cantidad de solicitudes por estado.
type ConteoSolicitudes struct {
	Pendientes int `json:"pendientes"`
	EnRevision int `json:"en_revision"`
	Aprobadas  int `json:"aprobadas"`
	Rechazadas int `json:"rechazadas"`
	Total      int `json:"total"`
}

// ProgresoActividad resume los créditos computables y pendientes por actividad.
type ProgresoActividad struct {
	IDActividad         int     `json:"id_actividad"`
	Nombre              string  `json:"nombre"`
	Aprobado            float64 `json:"aprobado"`
	Tope                float64 `json:"tope"`
	Computable          float64 `json:"computable"`
	Pendiente           float64 `json:"pendiente"`
	CantidadSolicitudes int     `json:"cantidad_solicitudes"`
}

// HistorialSolicitud representa un cambio de estado y quién lo realizó.
type HistorialSolicitud struct {
	FechaHora      string  `json:"fecha_hora"`
	EstadoAnterior *string `json:"estado_anterior"`
	EstadoNuevo    string  `json:"estado_nuevo"`
	Observacion    string  `json:"observacion"`
	NombreUsuario  string  `json:"nombre_usuario"`
	RolUsuario     string  `json:"rol_usuario"`
}

// ResumenAdministrativo reúne contadores globales del sistema.
type ResumenAdministrativo struct {
	Pendientes        int `json:"pendientes"`
	EnRevision        int `json:"en_revision"`
	Aprobadas         int `json:"aprobadas"`
	Rechazadas        int `json:"rechazadas"`
	AlumnosActivos    int `json:"alumnos_activos"`
	AlumnosCumplieron int `json:"alumnos_cumplieron"`
	SolicitudesHoy    int `json:"solicitudes_hoy"`
}

// SeguimientoAlumno describe el progreso y solicitudes pendientes de un alumno.
type SeguimientoAlumno struct {
	IDUsuario             int                 `json:"id_usuario"`
	Nombres               string              `json:"nombres"`
	Apellidos             string              `json:"apellidos"`
	Nombre                string              `json:"nombre"`
	NroCedula             int                 `json:"nro_cedula"`
	CodigoMatricula       string              `json:"codigo_matricula"`
	Carrera               string              `json:"carrera"`
	TotalAprobado         int                 `json:"total_aprobado"`
	Porcentaje            int                 `json:"porcentaje"`
	SolicitudesPendientes int                 `json:"solicitudes_pendientes"`
	Cumplido              bool                `json:"cumplido"`
	PorActividad          []ProgresoActividad `json:"por_actividad"`
}

// AÑADIDO PARA EXAMEN FINAL 1 - inicio
// ResumenCarrera reúne los indicadores de cumplimiento de una carrera.
type ResumenCarrera struct {
	Carrera                string  `json:"carrera"`
	TotalAlumnos           int     `json:"total_alumnos"`
	PromedioCAE            float64 `json:"promedio_cae"`
	Completaron            int     `json:"completaron"`
	PorcentajeCumplimiento float64 `json:"porcentaje_cumplimiento"`
}

// ResumenCarreras contiene el listado por carrera y los totales aplicables.
type ResumenCarreras struct {
	Carreras []ResumenCarrera `json:"carreras"`
	Totales  ResumenCarrera   `json:"totales"`
}

// AÑADIDO PARA EXAMEN FINAL 1 - fin
