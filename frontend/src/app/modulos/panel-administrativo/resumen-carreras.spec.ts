// Archivo resumen-carreras.spec.ts
// AÑADIDO PARA EXAMEN FINAL 1
// Prueba el servicio y la carga inicial del componente.
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { ResumenCarrerasService } from './resumen-carreras.service';
import { ResumenCarrerasComponent } from './resumen-carreras';

describe('ResumenCarreras', () => {
  let httpTesting: HttpTestingController;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ResumenCarrerasComponent],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();
    httpTesting = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    // AÑADIDO PARA EXAMEN FINAL 1 - inicio
    localStorage.removeItem('cae_token');
    // AÑADIDO PARA EXAMEN FINAL 1 - fin
    httpTesting.verify();
  });

  it('consulta el endpoint sin filtro y muestra totales', () => {
    const servicio = TestBed.inject(ResumenCarrerasService);
    servicio.obtener().subscribe((respuesta) => {
      expect(respuesta.totales.total_alumnos).toBe(3);
    });
    const request = httpTesting.expectOne('http://localhost:8080/api/admin/resumen-carreras');
    expect(request.request.method).toBe('GET');
    request.flush({
      carreras: [{ carrera: 'Informática', total_alumnos: 3, promedio_cae: 10.5, completaron: 1, porcentaje_cumplimiento: 33.3 }],
      totales: { carrera: 'Todas', total_alumnos: 3, promedio_cae: 10.5, completaron: 1, porcentaje_cumplimiento: 33.3 },
    });
  });

  it('reenvía el filtro seleccionado', () => {
    // AÑADIDO PARA EXAMEN FINAL 1 - inicio
    localStorage.setItem('cae_token', 'token-de-prueba');
    // AÑADIDO PARA EXAMEN FINAL 1 - fin
    const servicio = TestBed.inject(ResumenCarrerasService);
    servicio.obtener('Informática').subscribe();
    const request = httpTesting.expectOne(
      'http://localhost:8080/api/admin/resumen-carreras?carrera=Inform%C3%A1tica',
    );
    expect(request.request.method).toBe('GET');
    expect(request.request.headers.has('Authorization')).toBe(true);
    request.flush({ carreras: [], totales: { carrera: 'Todas', total_alumnos: 0, promedio_cae: 0, completaron: 0, porcentaje_cumplimiento: 0 } });
  });
});
