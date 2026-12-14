// Archivo resumen-carreras.service.ts
// AÑADIDO PARA EXAMEN FINAL 1
// Consulta el resumen por carrera con autorizacion y tiempo limite.
import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, timeout } from 'rxjs';
import { API_URL, AutenticacionService } from '../../nucleo/autenticacion.service';
import { ResumenCarreras } from './modelos/resumen-carreras';

@Injectable({ providedIn: 'root' })
export class ResumenCarrerasService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AutenticacionService);

  obtener(carrera = ''): Observable<ResumenCarreras> {
    const parametros = new URLSearchParams();
    if (carrera) {
      parametros.set('carrera', carrera);
    }
    const query = parametros.toString();
    return this.http
      .get<ResumenCarreras>(`${API_URL}/admin/resumen-carreras${query ? `?${query}` : ''}`, {
        headers: this.auth.encabezadosAutorizacion(),
      })
      .pipe(timeout({ first: 15000 }));
  }
}
