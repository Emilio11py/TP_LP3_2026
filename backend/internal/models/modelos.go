package models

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
	IDSolicitudCAE      int     `json:"id_solicitud_cae"`
	FechaSolicitud      string  `json:"fecha_solicitud"`
	HoraSolicitud       string  `json:"hora_solicitud"`
	IDActividad         int     `json:"id_actividad"`
	IDUsuarioSolicita   int     `json:"id_usuario_solicita"`
	EstadoSolicitud     string  `json:"estado_solicitud"` // 'PENDIENTE', 'APROBADO', 'RECHAZADO'
	Observaciones       string  `json:"observaciones"`
	ActividadNombre     string  `json:"actividad_nombre,omitempty"`
	CargaHorariaMinutos int     `json:"carga_horaria_en_minutos,omitempty"`
	CreditosCalculados  float64 `json:"creditos_calculados,omitempty"`
	FechaActividad      string  `json:"fecha_actividad"`
	SolicitanteNombre   string  `json:"solicitante_nombre"`
	SolicitanteEmail    string  `json:"solicitante_email"`
}
