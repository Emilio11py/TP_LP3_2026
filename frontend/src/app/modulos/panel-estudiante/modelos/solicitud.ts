// Archivo solicitud.ts
// Archivo TypeScript del Sistema CAE.
export interface SolicitudCAE {
  id_solicitud_cae: number;
  fecha_solicitud: string;
  hora_solicitud: string;
  id_actividad: number;
  id_usuario_solicita: number;
  estado_solicitud: 'PENDIENTE' | 'EN_REVISION' | 'APROBADO' | 'RECHAZADO' | string;
  observaciones: string;
  actividad_nombre: string;
  carga_horaria_en_minutos: number;
  creditos_calculados: number;
  creditos_reconocidos?: number | null;
  justificacion_ajuste: string;
  organizador: string;
  materia: string;
  semanas: number;
  horas_semanales: number;
  carrera: string;
  fecha_actividad: string;
  fecha_aprobacion_o_rechazo: string;
  revisor_nombre: string;
  revisor_rol: string;
  cargado_por_nombre: string;
  cargado_por_rol: string;
  solicitante_nombre: string;
  solicitante_email: string;
  solicitante_cedula: number;
  solicitante_matricula: string;
  solicitante_carrera: string;
}

export interface HistorialSolicitud {
  fecha_hora: string;
  estado_anterior: string | null;
  estado_nuevo: string;
  observacion: string;
  nombre_usuario: string;
  rol_usuario: string;
}

export interface ProgresoActividad {
  id_actividad: number;
  nombre: string;
  aprobado: number;
  tope: number;
  computable: number;
  pendiente: number;
  cantidad_solicitudes: number;
}

export interface ProgresoCAE {
  meta: number;
  total_aprobado: number;
  total_aprobado_sin_truncar: number;
  faltan: number;
  porcentaje: number;
  pendientes_estimado: number;
  rechazado_estimado: number;
  solicitudes: {
    pendientes: number;
    en_revision: number;
    aprobadas: number;
    rechazadas: number;
    total: number;
  };
  por_actividad: ProgresoActividad[];
}

export interface ReglaActividad {
  id_actividad: number;
  nombre: string;
  horas_por_credito: number;
  tope_acumulado: number;
  tope_por_solicitud?: number;
  campos_requeridos: string[];
  tasas_conferencia?: Record<string, number>;
}

export interface DocumentoSolicitud {
  id_documento: number;
  tipo_documento: string;
  observaciones: string;
}

export interface DatosSolicitud {
  id_actividad: number;
  fecha_actividad?: string;
  nombre_actividad?: string;
  horas?: number;
  organizador?: string;
  materia?: string;
  semanas?: number;
  horas_semanales?: number;
  carrera: string;
  id_usuario_solicitante?: number;
}

export interface SolicitudCreada {
  id_solicitud_cae: number;
}

export interface EstudianteCAE {
  id_usuario: number;
  nombres: string;
  apellidos: string;
  nro_cedula: number;
  codigo_matricula: string;
  carrera: string;
  email: string;
}
