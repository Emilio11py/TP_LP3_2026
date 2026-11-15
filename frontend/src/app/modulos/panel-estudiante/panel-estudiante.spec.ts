// Archivo panel-estudiante.spec.ts
// Archivo TypeScript del Sistema CAE.
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { AutenticacionService } from '../../nucleo/autenticacion.service';
import { PanelEstudiante } from './panel-estudiante';
import { SolicitudesService } from './solicitudes.service';

describe('PanelEstudiante', () => {
  let httpTesting: HttpTestingController;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [PanelEstudiante],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();
    httpTesting = TestBed.inject(HttpTestingController);
  });

  afterEach(() => httpTesting.verify());

  it('uses the authenticated API service to request student progress', () => {
    const service = TestBed.inject(SolicitudesService);
    let respuesta = false;
    service.progreso().subscribe((progreso) => {
      respuesta = progreso.meta === 20;
    });

    const request = httpTesting.expectOne('http://localhost:8080/api/progreso');
    expect(request.request.method).toBe('GET');
    request.flush({
      meta: 20,
      total_aprobado: 0,
      total_aprobado_sin_truncar: 0,
      faltan: 20,
      porcentaje: 0,
      pendientes_estimado: 0,
      solicitudes: { pendientes: 0, en_revision: 0, aprobadas: 0, rechazadas: 0, total: 0 },
      por_actividad: [],
    });
    expect(respuesta).toBe(true);
  });

  it('trunca en vivo la vista previa a un decimal', () => {
    TestBed.inject(AutenticacionService).usuarioActual.set({
      id_usuario: 1,
      nro_cedula: 1001,
      nombres: 'Estudiante',
      apellidos: 'Prueba',
      codigo_matricula: 'A001',
      email: 'estudiante@example.test',
      telefono_celular: '099000001',
      role_acceso: 'estudiante',
      carrera: 'Ing. Informática',
      activo: 1,
    });
    const fixture = TestBed.createComponent(PanelEstudiante);
    fixture.detectChanges();
    httpTesting.expectOne('http://localhost:8080/api/progreso').flush({
      meta: 20,
      total_aprobado: 0,
      total_aprobado_sin_truncar: 0,
      faltan: 20,
      porcentaje: 0,
      pendientes_estimado: 0,
      solicitudes: { pendientes: 0, en_revision: 0, aprobadas: 0, rechazadas: 0, total: 0 },
      por_actividad: [
        {
          id_actividad: 2,
          nombre: 'Cursos o Talleres',
          aprobado: 0,
          tope: 5,
          computable: 0,
          pendiente: 0,
          cantidad_solicitudes: 0,
        },
      ],
    });
    httpTesting.expectOne('http://localhost:8080/api/solicitudes').flush([]);
    httpTesting.expectOne('http://localhost:8080/api/actividades/reglas').flush([
      {
        id_actividad: 2,
        nombre: 'Cursos o Talleres',
        horas_por_credito: 16,
        tope_acumulado: 5,
        campos_requeridos: ['nombre', 'fecha', 'horas'],
      },
    ]);

    Reflect.set(fixture.componentInstance, 'actividadSeleccionada', {
      id_actividad: 2,
      nombre: 'Cursos o Talleres',
      horas_por_credito: 16,
      tope_acumulado: 5,
      campos_requeridos: ['nombre', 'fecha', 'horas'],
    });
    Reflect.set(fixture.componentInstance, 'datosFormulario', {
      nombre: 'Curso',
      fecha: '2026-10-20',
      horas: 25,
      materia: '',
      semanas: null,
      horasSemanales: null,
      organizador: '',
      tipoDocumento: 'CERTIFICADO',
      observaciones: '',
    });
    const vista = Reflect.get(fixture.componentInstance, 'vistaPrevia') as {
      estimado: number;
      formula: string;
    };
    expect(vista.estimado).toBe(1.5);
    expect(vista.formula).toContain('25 h ÷ 16 = 1,5 CAE');

    Reflect.set(fixture.componentInstance, 'actividadSeleccionada', {
      id_actividad: 3,
      nombre: 'Conferencias, congresos y seminarios',
      horas_por_credito: 16,
      tope_acumulado: 4,
      campos_requeridos: ['nombre', 'fecha', 'horas', 'organizador'],
      tasas_conferencia: { EXTERNO: 48 },
    });
    Reflect.set(fixture.componentInstance, 'datosFormulario', {
      nombre: 'Conferencia',
      fecha: '2026-10-20',
      horas: 4.8,
      materia: '',
      semanas: null,
      horasSemanales: null,
      organizador: 'EXTERNO',
      tipoDocumento: 'CERTIFICADO',
      observaciones: '',
    });
    const conferencia = Reflect.get(fixture.componentInstance, 'vistaPrevia') as {
      estimado: number;
      formula: string;
    };
    expect(conferencia.estimado).toBe(0.1);
    expect(conferencia.formula).toContain('4.8 h ÷ 48 = 0,1 CAE');
    fixture.destroy();
  });

  it('shows request counts separately from pending credits', () => {
    sessionStorage.removeItem('sistema-cae-panel-tab');
    TestBed.inject(AutenticacionService).usuarioActual.set({
      id_usuario: 1,
      nro_cedula: 1001,
      nombres: 'Estudiante',
      apellidos: 'Prueba',
      codigo_matricula: 'A001',
      email: 'estudiante@example.test',
      telefono_celular: '099000001',
      role_acceso: 'estudiante',
      carrera: 'Ing. Informática',
      activo: 1,
    });
    const fixture = TestBed.createComponent(PanelEstudiante);
    fixture.detectChanges();
    httpTesting.expectOne('http://localhost:8080/api/progreso').flush({
      meta: 20,
      total_aprobado: 2,
      total_aprobado_sin_truncar: 2.5,
      faltan: 17.5,
      porcentaje: 12,
      pendientes_estimado: 1.5,
      solicitudes: { pendientes: 2, en_revision: 1, aprobadas: 3, rechazadas: 1, total: 7 },
      por_actividad: [],
    });
    httpTesting.expectOne('http://localhost:8080/api/solicitudes').flush([]);
    httpTesting.expectOne('http://localhost:8080/api/actividades/reglas').flush([]);
    fixture.detectChanges();
    const status = fixture.nativeElement.querySelector('.summary-status') as HTMLElement;
    expect(status.textContent).toContain('Pendientes: 3');
    expect(status.textContent).toContain('(1 en revisión)');
    expect(status.textContent).toContain('Aceptadas: 3');
    expect(status.textContent).toContain('Rechazadas: 1');
    expect(status.textContent).not.toContain('CAE');
    fixture.destroy();
  });
});
