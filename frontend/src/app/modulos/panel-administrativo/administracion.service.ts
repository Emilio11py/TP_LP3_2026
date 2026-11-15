// Archivo administracion.service.ts
// Consuma la API de resumen y seguimiento administrativo.
import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { API_URL, AutenticacionService } from '../../nucleo/autenticacion.service';
import { SolicitudesService } from '../panel-estudiante/solicitudes.service';
import { ResumenAdministrativo, SeguimientoAlumno } from './modelos/administracion';

@Injectable({ providedIn: 'root' })
export class AdministracionService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AutenticacionService);
  private readonly solicitudes = inject(SolicitudesService);

  resumen(): Observable<ResumenAdministrativo> {
    return this.http.get<ResumenAdministrativo>(`${API_URL}/admin/resumen`, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  seguimiento(buscar: string, carrera: string, soloPendientes: boolean): Observable<SeguimientoAlumno[]> {
    const parametros = new URLSearchParams();
    if (buscar.trim()) {
      parametros.set('buscar', buscar.trim());
    }
    if (carrera) {
      parametros.set('carrera', carrera);
    }
    if (soloPendientes) {
      parametros.set('solo_pendientes', '1');
    }
    const query = parametros.toString();
    return this.http.get<SeguimientoAlumno[]>(
      `${API_URL}/admin/seguimiento${query ? `?${query}` : ''}`,
      { headers: this.auth.encabezadosAutorizacion() },
    );
  }

  solicitudesFiltradas(filtros: Record<string, string>) {
    return this.solicitudes.listarAdmin(filtros);
  }

  detalle(id: number) {
    return this.solicitudes.detalle(id);
  }

  progreso(idUsuario: number) {
    return this.solicitudes.progreso(idUsuario);
  }

  documentos(id: number) {
    return this.solicitudes.documentos(id);
  }

  historial(id: number) {
    return this.solicitudes.historial(id);
  }

  cambiarEstado(
    id: number,
    cambio: {
      estado: string;
      observaciones?: string;
      creditos_reconocidos?: number;
      justificacion_ajuste?: string;
    },
  ) {
    return this.solicitudes.cambiarEstado(id, cambio);
  }

  documento(id: number, ver: boolean) {
    return this.solicitudes.descargarDocumento(id, ver);
  }
}
