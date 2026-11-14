import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { AuthService, API_URL } from '../../core/auth.service';
import {
  DatosSolicitud,
  DocumentoSolicitud,
  EstudianteCAE,
  ProgresoCAE,
  ReglaActividad,
  SolicitudCAE,
  SolicitudCreada,
} from './models/solicitud';

const SOLICITUDES_URL = `${API_URL}/solicitudes`;

@Injectable({ providedIn: 'root' })
export class SolicitudesService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);

  listar(): Observable<SolicitudCAE[]> {
    return this.http.get<SolicitudCAE[]>(SOLICITUDES_URL, {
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

  subirDocumento(id: number, archivo: File, tipo: string, observaciones: string): Observable<void> {
    const formulario = new FormData();
    formulario.append('documento', archivo);
    formulario.append('tipo_documento', tipo);
    formulario.append('observaciones', observaciones);
    return this.http.post<void>(`${SOLICITUDES_URL}/${id}/documentos`, formulario, {
      headers: this.auth.encabezadosAutorizacion(),
    });
  }

  descargarDocumento(id: number): Observable<Blob> {
    return this.http.get(`${API_URL}/documentos/${id}`, {
      headers: this.auth.encabezadosAutorizacion(),
      responseType: 'blob',
    });
  }
}
