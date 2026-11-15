// Archivo solicitudes.service.ts
// Publica y consulta solicitudes CAE para el estudiante y el revisor.
import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { AutenticacionService, API_URL } from '../../nucleo/autenticacion.service';
import {
  DatosSolicitud,
  DocumentoSolicitud,
  EstudianteCAE,
  HistorialSolicitud,
  ProgresoCAE,
  ReglaActividad,
  SolicitudCAE,
  SolicitudCreada,
} from './modelos/solicitud';

const SOLICITUDES_URL = `${API_URL}/solicitudes`;

@Injectable({ providedIn: 'root' })
export class SolicitudesService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AutenticacionService);

  listar(): Observable<SolicitudCAE[]> {
    return this.http.get<SolicitudCAE[]>(SOLICITUDES_URL, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  listarAdmin(filtros: Record<string, string>): Observable<SolicitudCAE[]> {
    const parametros = new URLSearchParams();
    for (const [clave, valor] of Object.entries(filtros)) {
      if (valor.trim()) {
        parametros.set(clave, valor.trim());
      }
    }
    const query = parametros.toString();
    return this.http.get<SolicitudCAE[]>(query ? `${SOLICITUDES_URL}?${query}` : SOLICITUDES_URL, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  progreso(idUsuario?: number): Observable<ProgresoCAE> {
    const url = idUsuario === undefined ? `${API_URL}/progreso` : `${API_URL}/progreso?id_usuario=${idUsuario}`;
    return this.http.get<ProgresoCAE>(url, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  listarEstudiantes(buscar: string): Observable<EstudianteCAE[]> {
    const parametro = encodeURIComponent(buscar);
    return this.http.get<EstudianteCAE[]>(`${API_URL}/estudiantes?buscar=${parametro}`, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  reglas(): Observable<ReglaActividad[]> {
    return this.http.get<ReglaActividad[]>(`${API_URL}/actividades/reglas`, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  crear(datos: DatosSolicitud): Observable<SolicitudCreada> {
    return this.http.post<SolicitudCreada>(SOLICITUDES_URL, datos, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  detalle(id: number): Observable<SolicitudCAE> {
    return this.http.get<SolicitudCAE>(`${SOLICITUDES_URL}/${id}`, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  documentos(id: number): Observable<DocumentoSolicitud[]> {
    return this.http.get<DocumentoSolicitud[]>(`${SOLICITUDES_URL}/${id}/documentos`, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  historial(id: number): Observable<HistorialSolicitud[]> {
    return this.http.get<HistorialSolicitud[]>(`${SOLICITUDES_URL}/${id}/historial`, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  cambiarEstado(
    id: number,
    cambio: {
      estado: string;
      observaciones?: string;
      creditos_reconocidos?: number;
      justificacion_ajuste?: string;
    },
  ): Observable<SolicitudCAE> {
    return this.http.patch<SolicitudCAE>(`${SOLICITUDES_URL}/${id}/estado`, cambio, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  subirDocumento(id: number, archivo: File, tipo: string, observaciones: string): Observable<void> {
    const formulario = new FormData();
    formulario.append('documento', archivo);
    formulario.append('tipo_documento', tipo);
    formulario.append('observaciones', observaciones);
    return this.http.post<void>(`${SOLICITUDES_URL}/${id}/documentos`, formulario, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  descargarDocumento(id: number, ver = false): Observable<Blob> {
    return this.http.get(`${API_URL}/documentos/${id}${ver ? '?ver=1' : ''}`, {
      headers: this.auth.encabezadosAutorizacion(),
      responseType: 'blob',
    });
  }
}
