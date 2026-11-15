// Archivo administracion.ts
// Archivo TypeScript del Sistema CAE.
import { ProgresoActividad, SolicitudCAE } from '../../panel-estudiante/modelos/solicitud';

export interface ResumenAdministrativo {
  pendientes: number;
  en_revision: number;
  aprobadas: number;
  rechazadas: number;
  alumnos_activos: number;
  alumnos_cumplieron: number;
  solicitudes_hoy: number;
}

export interface SeguimientoAlumno {
  id_usuario: number;
  nombres: string;
  apellidos: string;
  nombre: string;
  nro_cedula: number;
  codigo_matricula: string;
  carrera: string;
  total_aprobado: number;
  porcentaje: number;
  solicitudes_pendientes: number;
  cumplido: boolean;
  por_actividad: ProgresoActividad[];
}

export type EstadoFiltro =
  | ''
  | 'PENDIENTE,EN_REVISION'
  | 'PENDIENTE'
  | 'EN_REVISION'
  | 'APROBADO'
  | 'RECHAZADO';

export interface FiltrosSolicitudes {
  buscar: string;
  estado: EstadoFiltro;
  id_actividad: string;
  carrera: string;
  desde: string;
  hasta: string;
}

export type SolicitudAdmin = SolicitudCAE;
